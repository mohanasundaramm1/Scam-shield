"""Reference send scorer. Reads config/risk/send_rules.yaml and scores a feature dict.

The Go scorer (backend/internal/modules/risk) must produce identical output for every vector in
fixtures/scorer_vectors.json. This file is a development tool: it interprets an allowlisted AST for the small rule expression language. No Python eval is used.
"""
from __future__ import annotations
import ast, hashlib, os, re
from decimal import Decimal
from pathlib import Path
from types import SimpleNamespace
import yaml

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
RULES_PATH = os.path.join(ROOT, "config", "risk", "send_rules.yaml")


def load_rules(path: str = RULES_PATH) -> dict:
    body = Path(path).read_bytes()
    rules = yaml.safe_load(body)
    validate_rules(rules)
    rules["_sha256"] = hashlib.sha256(body).hexdigest()
    return rules


_QNUM = re.compile(r'"(-?[0-9]+(?:\.[0-9]+)?)"')


FIELDS = {"amount", "kyt.risk", "kyt.categories", "destination.first_use", "destination.on_watchlist",
          "history.send_count", "history.median_amount", "history.new_destinations_24h", "account.age_days",
          "account.total_balance", "account.hours_since_security_change", "account.fiat_deposit_72h",
          "session.device_age_hours", "note.matches_keywords", "band", "reason_codes"}


def _compile(expr):
    tree = ast.parse(expr, mode="eval")
    def check(n):
        if isinstance(n, ast.Expression): check(n.body)
        elif isinstance(n, ast.Attribute):
            if not isinstance(n.value, ast.Name) or n.value.id+"."+n.attr not in FIELDS:
                raise ValueError("unknown field")
        elif isinstance(n, ast.Name):
            if n.id not in FIELDS: raise ValueError("unknown field")
        elif isinstance(n, ast.Constant):
            if type(n.value) not in (str, int, bool): raise ValueError("unsupported literal")
        elif isinstance(n, ast.BoolOp) and isinstance(n.op, (ast.And, ast.Or)):
            for x in n.values: check(x)
        elif isinstance(n, ast.UnaryOp) and isinstance(n.op, ast.Not): check(n.operand)
        elif isinstance(n, ast.BinOp) and isinstance(n.op, (ast.Mult, ast.Div)):
            check(n.left); check(n.right)
        elif isinstance(n, ast.Compare) and all(isinstance(x,(ast.Eq,ast.NotEq,ast.Lt,ast.LtE,ast.Gt,ast.GtE,ast.In,ast.NotIn)) for x in n.ops):
            check(n.left)
            for x in n.comparators: check(x)
        else: raise ValueError("unsupported expression")
    check(tree)
    numeric = {"amount", "history.send_count", "history.median_amount", "history.new_destinations_24h", "account.age_days", "account.total_balance", "account.hours_since_security_change", "account.fiat_deposit_72h", "session.device_age_hours"}
    boolean = {"destination.first_use", "destination.on_watchlist", "note.matches_keywords"}
    def kind(n):
        if isinstance(n, ast.Constant):
            if type(n.value) is bool: return 'bool'
            if type(n.value) is int or (isinstance(n.value,str) and re.fullmatch(r"-?[0-9]+(?:\.[0-9]+)?",n.value)): return 'number'
            return 'string'
        if isinstance(n,(ast.Name,ast.Attribute)):
            field=n.id if isinstance(n,ast.Name) else n.value.id+'.'+n.attr
            return 'number' if field in numeric else 'bool' if field in boolean else 'strings' if field in ('kyt.categories','reason_codes') else 'string'
        if isinstance(n,ast.BinOp):
            if kind(n.left)!='number' or kind(n.right)!='number': raise ValueError('arithmetic requires decimals')
            return 'number'
        if isinstance(n,ast.BoolOp):
            if any(kind(x)!='bool' for x in n.values): raise ValueError('boolean expression required')
            return 'bool'
        if isinstance(n,ast.UnaryOp):
            if kind(n.operand)!='bool':raise ValueError('not requires boolean')
            return 'bool'
        left=kind(n.left)
        for op,rhs in zip(n.ops,n.comparators):
            right=kind(rhs)
            if isinstance(op,(ast.In,ast.NotIn)):
                if (left,right)!=('string','strings'): raise ValueError('membership requires string and string list')
            elif left!=right or (isinstance(op,(ast.Lt,ast.LtE,ast.Gt,ast.GtE)) and left!='number'):
                raise ValueError('incompatible comparison')
            left=right
        return 'bool'
    if kind(tree.body)!='bool': raise ValueError('rule must return boolean')
    return tree.body


def _evaluate(n, ns):
    if isinstance(n, ast.Constant):
        return Decimal(n.value) if isinstance(n.value,str) and re.fullmatch(r"-?[0-9]+(?:\.[0-9]+)?",n.value) else n.value
    if isinstance(n, ast.Name): return ns[n.id]
    if isinstance(n, ast.Attribute): return getattr(ns[n.value.id], n.attr)
    if isinstance(n, ast.BoolOp):
        return all(_evaluate(x,ns) for x in n.values) if isinstance(n.op,ast.And) else any(_evaluate(x,ns) for x in n.values)
    if isinstance(n, ast.UnaryOp): return not _evaluate(n.operand,ns)
    if isinstance(n, ast.BinOp):
        a,b=_evaluate(n.left,ns),_evaluate(n.right,ns)
        return a*b if isinstance(n.op,ast.Mult) else a/b
    a=_evaluate(n.left,ns)
    for op,rhs in zip(n.ops,n.comparators):
        b=_evaluate(rhs,ns)
        if isinstance(op,ast.Eq): ok=a==b
        elif isinstance(op,ast.NotEq): ok=a!=b
        elif isinstance(op,ast.Lt): ok=a<b
        elif isinstance(op,ast.LtE): ok=a<=b
        elif isinstance(op,ast.Gt): ok=a>b
        elif isinstance(op,ast.GtE): ok=a>=b
        elif isinstance(op,ast.In): ok=a in b
        else: ok=a not in b
        if not ok: return False
        a=b
    return True


def validate_rules(rules):
    if type(rules['version']) is not int or rules['version'] < 1: raise ValueError('invalid version')
    codes=[]
    for item in rules['blocks']+rules['factors']:
        codes.append(item['code']); _compile(item['when'])
    if len(set(codes))!=len(codes): raise ValueError('duplicate reason code')
    for item in rules['factors']:
        if type(item['points']) is not int or not 0 <= item['points'] <= 100: raise ValueError('invalid points')
    for expr in rules['scam_check_required']: _compile(expr)
    if set(rules['bands']) != {'low','medium','high'}: raise ValueError('invalid bands')
    covered=[]
    for limits in rules['bands'].values():
        lo,hi=limits['min'],limits['max']
        if type(lo) is not int or type(hi) is not int or not 0<=lo<=hi<=100: raise ValueError('invalid band')
        covered.extend(range(lo,hi+1))
    if sorted(covered)!=list(range(101)): raise ValueError('bands overlap or have gaps')
    for code in codes+['scorer_unavailable']:
        if any(not rules['explanations'].get(code,{}).get(loc) for loc in ('en','es')): raise ValueError('missing explanation: '+code)
    if type(rules['release']['residual_limit']) is not int or not 0<=rules['release']['residual_limit']<=100: raise ValueError('invalid release limit')
    required={'low_known','low_first_use','medium_known','medium_first_use'}
    if set(rules['routing'])!=required or any(v not in ('queued','cooling_off') for v in rules['routing'].values()): raise ValueError('invalid routing')
    if rules['release'].get('recheck_kyt') is not True: raise ValueError('release screening is mandatory')
    if 'band == "high"' not in rules['scam_check_required']: raise ValueError('high band must be held')


def band_for(value, rules):
    if type(value) is not int or not 0<=value<=100: raise ValueError('score out of range')
    return next(name for name,r in rules['bands'].items() if r['min']<=value<=r['max'])


def _ns(f: dict, extra: dict | None = None) -> dict:
    def sn(d):
        return SimpleNamespace(**d)
    ns = {
        "D": Decimal,
        "amount": Decimal(f["amount"]),
        "kyt": sn({"risk": f["kyt_risk"], "categories": list(f.get("kyt_categories", []))}),
        "destination": sn({"first_use": f["first_use"], "on_watchlist": f.get("on_watchlist", False)}),
        "history": sn({"send_count": f["history_send_count"], "median_amount": Decimal(f["history_median"]),
                        "new_destinations_24h": f.get("new_destinations_24h", 0)}),
        "account": sn({"age_days": f["account_age_days"], "total_balance": Decimal(f["total_balance"]),
                        "hours_since_security_change": f.get("hours_since_security_change", 10**6),
                        "fiat_deposit_72h": Decimal(f.get("fiat_deposit_72h", "0"))}),
        "session": sn({"device_age_hours": f.get("device_age_hours", 10**6)}),
        "note": sn({"matches_keywords": False}),
    }
    if extra:
        ns.update(extra)
    return ns


def _truthy(code, ns) -> bool:
    try:
        return bool(_evaluate(code, ns))
    except (ZeroDivisionError, ArithmeticError):
        return False


def note_matches(note: str | None, keywords: list[str]) -> bool:
    if not note:
        return False
    text = " " + re.sub(r"[^a-z0-9 ]", " ", note.lower()) + " "
    return any(f" {k} " in text for k in keywords)


def score(f: dict, rules: dict | None = None) -> dict:
    rules = rules or load_rules()
    ns = _ns(f)
    kw = next((x.get("keywords", []) for x in rules["factors"] if x["code"] == "note_keywords"), [])
    ns["note"] = SimpleNamespace(matches_keywords=note_matches(f.get("note"), kw))

    blocks = [b["code"] for b in rules["blocks"] if _truthy(_compile(b["when"]), ns)]
    if blocks:
        return {"score": 100, "band": "high", "reason_codes": blocks, "factors": [], "blocked": True,
                "scam_check_required": False, "route": "blocked", "warning_required": False,
                "rule_set_version": rules["version"], "rule_set_sha256": rules["_sha256"]}

    hits = [(x["code"], x["points"]) for x in rules["factors"] if _truthy(_compile(x["when"]), ns)]
    hits.sort(key=lambda h: (-h[1], h[0]))
    total = min(100, sum(p for _, p in hits))
    band = band_for(total, rules)
    codes = [c for c, _ in hits]
    ns2 = dict(ns, band=band, reason_codes=codes)
    check = any(_truthy(_compile(line), ns2) for line in rules["scam_check_required"])
    if check:
        route = "held_for_check"
    else:
        key = f'{band if band != "high" else "medium"}_{"first_use" if f["first_use"] else "known"}'
        route = rules["routing"][key]
    return {"score": total, "band": band, "reason_codes": codes, "factors": [{"code": c, "points": p} for c, p in hits],
            "blocked": False, "scam_check_required": check, "route": route,
            "warning_required": band == "medium" and not f["first_use"] and not check,
            "rule_set_version": rules["version"], "rule_set_sha256": rules["_sha256"]}


def after_check(residual, any_flag, first_use, rules=None, *, kyt_risk="low", blocked=False, complete=True, screening_ok=True):
    """Decision precedence; residual must be a fresh rescore under the pinned rules."""
    rules = rules or load_rules()
    if blocked or residual.get("blocked") or kyt_risk in ("high", "sanctioned"):
        return "blocked"
    if any_flag:
        return "awaiting_callback"
    if not screening_ok:
        return "held_for_check"
    if not complete:
        return "held_for_check"
    if kyt_risk == "medium" or residual["score"] >= rules["release"]["residual_limit"]:
        return "awaiting_callback"
    if kyt_risk != "low": raise ValueError("unknown KYT risk")
    return "cooling_off" if first_use else "queued"


SEVERE_SIGNALS = {"remote_access", "told_what_to_say"}


def staff_release_target(first_use, signals, callbacks, *, gap_seconds=600):
    """Where a staff release goes once two officers approve, or why it is refused.

    callbacks: times in seconds of successful callbacks (phone on file, reached, genuine_confirmed), oldest first.
    A severe signal needs a second callback at least gap_seconds after the first and always goes through cooling-off.
    """
    severe = bool(SEVERE_SIGNALS & set(signals))
    if severe and (len(callbacks) < 2 or callbacks[-1] - callbacks[0] < gap_seconds):
        return "callback_required"
    return "cooling_off" if first_use or severe else "queued"

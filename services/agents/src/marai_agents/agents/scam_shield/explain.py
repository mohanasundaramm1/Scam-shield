"""Customer-facing explanation and the fixed closing texts. Explanations come only from the catalogue sentences Go
returns for the send's reason codes; closing text is read from the prompt files so it exists in one place."""
import re
from pathlib import Path

PROMPTS = Path(__file__).resolve().parent / "prompts"

INTRO = {
    "en": "Your send is on hold for a quick safety check. You can cancel it any time before signing starts. Here is why we paused it:",
    "es": "Tu envío está en espera para una revisión de seguridad rápida. Puedes cancelarlo en cualquier momento antes de que empiece la firma. Esto es por qué lo pausamos:",
}
TEAM_MESSAGE = {
    "en": "This check will continue with a member of our team.",
    "es": "Esta revisión continuará con un miembro de nuestro equipo.",
}
SAFE_LINE = {
    "en": "A member of our team will help with this check.",
    "es": "Un miembro de nuestro equipo te ayudará con esta revisión.",
}


# Sent once if the customer asks to change language. The check keeps going in the account language (agent.md section 6).
LANGUAGE_LINE = ("To change the language, please use the language setting in your account. "
                 "Para cambiar el idioma, usa la configuración de idioma de tu cuenta.")
_LANG = r"(spanish|english|espa[ñn]ol|ingl[eé]s)"
_LANG_REQUEST = re.compile(
    rf"\b(speak|talk|write|reply|answer|switch|change|continue|habl\w*|escrib\w*|respond\w*|cambi\w*|contin\w*)\b[^.?!]{{0,30}}\b{_LANG}\b"
    rf"|\b(in|en|to|a)\s+{_LANG}\b|\b{_LANG}\s+(please|por favor)\b", re.IGNORECASE)


def asks_for_language(text: str) -> bool:
    return bool(_LANG_REQUEST.search(text))


def explanation(sentences: list[str], locale: str) -> str:
    return " ".join([INTRO.get(locale, INTRO["en"]), *sentences])


def closing(locale: str, which: str) -> str:
    """which: 'handoff' (first bullet) or 'no_signs' (second)."""
    text = (PROMPTS / f"{locale if locale in ('en', 'es') else 'en'}.md").read_text()
    body = next(s for s in re.split(r"^## ", text, flags=re.M) if s.lower().startswith(("closing", "mensajes de cierre")))
    quoted = re.findall(r'^- [^:]+: "(.*)"\s*$', body, re.M)
    return quoted[0 if which == "handoff" else 1]

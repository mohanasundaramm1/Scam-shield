"""The six questions in the spec's order, plus simpler wording for the one re-ask. Meaning never changes."""
ORDER = ["Q1", "Q2", "Q3", "Q4", "Q5", "Q6"]

QUESTIONS = {
    "en": {
        "Q1": "Did someone you've only met online, or haven't met in person, ask you to make this send?",
        "Q2": "Is anyone pushing you to send this quickly, or asking you to keep it secret?",
        "Q3": "Were you promised profits, guaranteed returns, or help getting back money you lost?",
        "Q4": "Did someone contact you saying they're from a company, a bank, the government, or tech support, and tell you to move money?",
        "Q5": "Has anyone asked you to install an app, share your screen, or give them access to your device or account?",
        "Q6": "Has anyone told you what to say to us, or how to answer these questions?",
    },
    "es": {
        "Q1": "¿Alguien que solo conoces por internet, o a quien no has visto en persona, te pidió hacer este envío?",
        "Q2": "¿Alguien te está presionando para enviar esto rápido, o te pidió que lo mantengas en secreto?",
        "Q3": "¿Te prometieron ganancias, rendimientos garantizados o ayuda para recuperar dinero que perdiste?",
        "Q4": "¿Alguien te contactó diciendo que es de una empresa, un banco, el gobierno o soporte técnico, y te dijo que movieras dinero?",
        "Q5": "¿Alguien te pidió instalar una aplicación, compartir tu pantalla o darle acceso a tu dispositivo o cuenta?",
        "Q6": "¿Alguien te dijo qué decirnos, o cómo responder estas preguntas?",
    },
}

REASK = {
    "en": "I want to be sure I understood. In simple words: {q}",
    "es": "Quiero asegurarme de haber entendido. En palabras simples: {q}",
}
SIMPLE = {
    "en": {
        "Q1": "Did a person you only know online ask you to send this money?",
        "Q2": "Is someone rushing you, or telling you to keep this secret?",
        "Q3": "Did anyone promise you profit, or promise to get your lost money back?",
        "Q4": "Did someone say they are from a bank, a company, the government or tech support and tell you to move money?",
        "Q5": "Did anyone ask you to install an app, share your screen, or get into your device or account?",
        "Q6": "Did anyone tell you what to say, or how to answer these questions?",
    },
    "es": {
        "Q1": "¿Una persona que solo conoces por internet te pidió enviar este dinero?",
        "Q2": "¿Alguien te apura, o te dice que lo mantengas en secreto?",
        "Q3": "¿Alguien te prometió ganancias, o recuperar tu dinero perdido?",
        "Q4": "¿Alguien dijo ser de un banco, una empresa, el gobierno o soporte técnico y te dijo que movieras dinero?",
        "Q5": "¿Alguien te pidió instalar una app, compartir tu pantalla o entrar a tu dispositivo o cuenta?",
        "Q6": "¿Alguien te dijo qué decir, o cómo responder estas preguntas?",
    },
}


def question_text(locale: str, qid: str, reask: bool = False) -> str:
    loc = locale if locale in QUESTIONS else "en"
    if reask:
        return REASK[loc].format(q=SIMPLE[loc][qid])
    return QUESTIONS[loc][qid]


def next_question(qid: str | None) -> str | None:
    i = 0 if qid is None else ORDER.index(qid) + 1
    return ORDER[i] if i < len(ORDER) else None


def classify_rules(text: str, model_class: str) -> str:
    """Rules applied after the model: empty or one-character answers are unclear (agent.md section 4)."""
    return "unclear" if len(text.strip()) <= 1 else model_class

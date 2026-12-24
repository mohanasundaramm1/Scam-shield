// Customer-facing text in the two supported languages. The language comes from the server (Me.locale), never from the browser.
export type Locale = "en" | "es";

const en = {
  labBanner: "Lab environment — no real money",
  switchRole: "Switch role",
  pickRole: "Who do you want to be?",
  pickRoleSub: "Pick a customer to make a send, a fraud officer to review one, or the lab admin to watch everything.",
  customer: "Customer", officerA: "Fraud officer A", officerB: "Fraud officer B", labAdmin: "Lab admin",
  balance: "Balance", send: "Send crypto", recentSends: "Recent sends", noSends: "No sends yet.",
  asset: "Asset", destination: "Destination address", pickLabAddress: "Pick a lab address", amount: "Amount", note: "Note (optional)",
  noteHint: "Up to 140 characters", newDevice: "Lab only: this device is new", submit: "Review and send", sending: "Sending…",
  estimate: "About", available: "Available",
  errEmpty: "Enter an amount.", errFormat: "Use digits and one decimal point.", errPrecision: "Too many decimal places for this asset.",
  errZero: "The amount must be more than zero.", errOver: "That is more than your balance.", errAddr: "That address does not look right for this network.",
  scoring: "Running safety checks", scoringSub: "This takes a moment.",
  holdTitle: "On hold for a safety check", holdSub: "Your funds are set aside. You can cancel before signing starts.",
  callbackTitle: "Our fraud team will call you", callbackSub: "We will call the number on your account ending in {last4}. You can cancel before signing starts.",
  coolingTitle: "New address", coolingSub: "This send will go out at {time}. You can cancel until then.",
  blockedTitle: "We can't send to this address", blockedSub: "Please contact support if you think this is a mistake.",
  failedTitle: "This send failed", failedHeld: "Your funds are still being held.", failedReleased: "Your funds are available.",
  cancelledTitle: "Cancelled", cancelledSub: "Your funds are available.",
  queuedTitle: "Ready to send", signingTitle: "Signing", submittedTitle: "Submitted", confirmedTitle: "Confirmed",
  cancel: "Cancel this send", cancelling: "Cancelling…", delayed: "This is taking longer than usual.",
  warning: "Heads up", steps: "Progress",
  formTitle: "A few quick questions", formSub: "Our assistant is not available, so please answer these.",
  f1: "Did someone you have only met online or never met in person ask you to make this send?",
  f2: "Is anyone pressuring you or asking for secrecy, promising profits or recovery of lost money, or claiming to be from an organization and telling you to move money?",
  f3: "Has anyone asked to install an app, share your screen, access your device or account, or told you how to answer us?",
  yes: "Yes", no: "No", submitForm: "Submit answers", formConflict: "Your check changed. Please reload and try again.",
  agentName: "Scam Shield agent", agentAsking: "Question {n} of 6", agentWaitingYou: "Waiting for your answer", agentThinking: "Reading your answer", agentDone: "Check complete", agentRole: "Automated assistant. It asks and records; people decide.",
  edit: "Edit", reviewTitle: "Review your send", to: "To", network: "Network", fee: "Network fee", eta: "Arrives in", etaValue: "about 10 minutes", step1: "Step 1 of 2", step2: "Step 2 of 2", review: "Review", confirmSend: "Confirm and send", max: "Max", optional: "optional",
  shieldReview: "We check every send before it is signed. If it looks unusual we pause it and ask a few quick questions. Your funds stay in your wallet until it is approved.",
  shieldOn: "Scam Shield checks every send before it is signed.",
  chatTitle: "Safety check chat", chatEmpty: "The assistant will write to you here.", typing: "The assistant is typing",
  inputLabel: "Your answer", inputPlaceholder: "Type your answer", sendMsg: "Send", waitNext: "Waiting for the next question…", charsLeft: "{n} characters left",
  you: "You", assistant: "Assistant", loading: "Loading…", error: "Something went wrong. Please try again.",
  notLoggedIn: "Please pick a role first.", backToSend: "Home",
  comingFraud: "The fraud console is built in the next step.", comingLab: "The lab panel is built in the next step.",
};

const es: typeof en = {
  labBanner: "Entorno de laboratorio — sin dinero real",
  switchRole: "Cambiar de rol",
  pickRole: "¿Quién quieres ser?",
  pickRoleSub: "Elige un cliente para hacer un envío, un oficial de fraude para revisarlo, o el administrador del laboratorio.",
  customer: "Cliente", officerA: "Oficial de fraude A", officerB: "Oficial de fraude B", labAdmin: "Administrador del laboratorio",
  balance: "Saldo", send: "Enviar cripto", recentSends: "Envíos recientes", noSends: "Aún no hay envíos.",
  asset: "Activo", destination: "Dirección de destino", pickLabAddress: "Elegir una dirección del laboratorio", amount: "Monto", note: "Nota (opcional)",
  noteHint: "Hasta 140 caracteres", newDevice: "Solo laboratorio: este dispositivo es nuevo", submit: "Revisar y enviar", sending: "Enviando…",
  estimate: "Aprox.", available: "Disponible",
  errEmpty: "Escribe un monto.", errFormat: "Usa dígitos y un solo punto decimal.", errPrecision: "Demasiados decimales para este activo.",
  errZero: "El monto debe ser mayor que cero.", errOver: "Es más que tu saldo.", errAddr: "Esa dirección no parece correcta para esta red.",
  scoring: "Haciendo revisiones de seguridad", scoringSub: "Tarda un momento.",
  holdTitle: "En espera por una revisión de seguridad", holdSub: "Tus fondos están reservados. Puedes cancelar antes de que empiece la firma.",
  callbackTitle: "Nuestro equipo de fraude te llamará", callbackSub: "Llamaremos al número de tu cuenta que termina en {last4}. Puedes cancelar antes de que empiece la firma.",
  coolingTitle: "Dirección nueva", coolingSub: "Este envío saldrá a las {time}. Puedes cancelar hasta entonces.",
  blockedTitle: "No podemos enviar a esta dirección", blockedSub: "Contacta a soporte si crees que es un error.",
  failedTitle: "Este envío falló", failedHeld: "Tus fondos siguen reservados.", failedReleased: "Tus fondos están disponibles.",
  cancelledTitle: "Cancelado", cancelledSub: "Tus fondos están disponibles.",
  queuedTitle: "Listo para enviar", signingTitle: "Firmando", submittedTitle: "Enviado", confirmedTitle: "Confirmado",
  cancel: "Cancelar este envío", cancelling: "Cancelando…", delayed: "Esto está tardando más de lo normal.",
  warning: "Atención", steps: "Progreso",
  formTitle: "Unas preguntas rápidas", formSub: "Nuestro asistente no está disponible, así que responde estas preguntas.",
  f1: "¿Alguien que conociste solo por internet o nunca has visto en persona te pidió hacer este envío?",
  f2: "¿Alguien te presiona o pide secreto, promete ganancias o recuperar dinero perdido, o dice representar a una organización y te pide mover dinero?",
  f3: "¿Alguien te pidió instalar una aplicación, compartir pantalla, acceder a tu dispositivo o cuenta, o te dijo cómo respondernos?",
  yes: "Sí", no: "No", submitForm: "Enviar respuestas", formConflict: "Tu revisión cambió. Recarga e inténtalo de nuevo.",
  agentName: "Agente Scam Shield", agentAsking: "Pregunta {n} de 6", agentWaitingYou: "Esperando tu respuesta", agentThinking: "Leyendo tu respuesta", agentDone: "Revisión completa", agentRole: "Asistente automático. Pregunta y registra; las personas deciden.",
  edit: "Editar", reviewTitle: "Revisa tu envío", to: "Para", network: "Red", fee: "Comisión de red", eta: "Llega en", etaValue: "unos 10 minutos", step1: "Paso 1 de 2", step2: "Paso 2 de 2", review: "Revisar", confirmSend: "Confirmar y enviar", max: "Máx.", optional: "opcional",
  shieldReview: "Revisamos cada envío antes de firmarlo. Si algo parece raro, lo pausamos y te hacemos unas preguntas rápidas. Tus fondos siguen en tu cuenta hasta que se apruebe.",
  shieldOn: "Scam Shield revisa cada envío antes de firmarlo.",
  chatTitle: "Chat de revisión de seguridad", chatEmpty: "El asistente te escribirá aquí.", typing: "El asistente está escribiendo",
  inputLabel: "Tu respuesta", inputPlaceholder: "Escribe tu respuesta", sendMsg: "Enviar", waitNext: "Esperando la siguiente pregunta…", charsLeft: "Quedan {n} caracteres",
  you: "Tú", assistant: "Asistente", loading: "Cargando…", error: "Algo salió mal. Inténtalo de nuevo.",
  notLoggedIn: "Primero elige un rol.", backToSend: "Inicio",
  comingFraud: "La consola de fraude se construye en el siguiente paso.", comingLab: "El panel del laboratorio se construye en el siguiente paso.",
};

export type Key = keyof typeof en;
const dict = { en, es };

export function t(locale: Locale | undefined, key: Key, vars: Record<string, string | number> = {}): string {
  let s: string = (dict[locale ?? "en"] ?? en)[key];
  for (const [k, v] of Object.entries(vars)) s = s.replace(`{${k}}`, String(v));
  return s;
}

// Match the entire question. A date, disk or memory reference inside another
// request must never replace that request with a local machine reading.
const clock = [
  /^(?:hoe laat is het(?: nu| op dit moment)?|wat is de (?:huidige |lokale )?tijd|what time is it(?: now| right now)?|(?:what's|what is) the (?:current |local )?time)$/,
  /^(?:(?:welke|wat voor|wat voor een) (?:dag|datum|dag van de week) is het(?: vandaag| nu)?|welke (?:dag|datum) is vandaag|wat is (?:de (?:huidige )?datum(?: van vandaag)?|vandaag (?:de datum|voor dag))|de hoeveelste is het(?: vandaag)?|vandaag(?: is)? welke dag)$/,
  /^(?:(?:what|which) (?:day|date|day of the week) is (?:it(?: today)?|today)|(?:what is|what's) (?:today's date|the (?:current )?date(?: today)?)|today(?: is)? what day)$/,
  /^(?:wat is de (?:huidige )?(?:datum en tijd|tijd en datum)|(?:what's|what is) the (?:current )?(?:date and time|time and date))$/,
];

const driveNL =
  "(?:(?:de|deze|mijn) )?(?:carryon(?:drive)?|usb[ -]?(?:stick|schijf|drive)|stick|schijf)";
const driveEN =
  "(?:(?:the|this|my) )?(?:carryon(?:drive)?|usb[ -]?(?:stick|disk|drive)|drive)";
const storage = [
  /^(?:hoeveel (?:vrije )?(?:ruimte|schijfruimte|opslagruimte|opslag) (?:is er|heb ik)(?: nog)? (?:over|vrij|beschikbaar))$/,
  new RegExp(
    `^hoeveel (?:vrije )?(?:ruimte|schijfruimte|opslagruimte|opslag) (?:staat er|heb ik) (?:nog )?op ${driveNL}(?: vrij| over| beschikbaar)?$`,
  ),
  /^(?:how much (?:free space|storage space|disk space) (?:is left|do i have left)|how much space (?:is left|do i have left))$/,
  new RegExp(
    `^hoeveel (?:vrije |gebruikte |beschikbare )?(?:ruimte|schijfruimte|opslagruimte|opslag|gb) (?:is er|is|heb ik)(?: nu)?(?: nog)?(?: vrij| beschikbaar| over| in gebruik| gebruikt| bezet)? op ${driveNL}(?: vrij| over| beschikbaar| in gebruik| gebruikt| bezet)?$`,
  ),
  new RegExp(
    `^hoeveel (?:ruimte|schijfruimte|opslagruimte|opslag|gb) (?:heeft ${driveNL}(?: nog)?(?: vrij| over)?|gebruik ik op ${driveNL})$`,
  ),
  new RegExp(`^hoe (?:vol|groot) is ${driveNL}$`),
  new RegExp(
    `^how much (?:free |available |used )?(?:space|storage|storage space|disk space) (?:is(?: there)?(?: left| free| available| used| in use)?|do i have(?: left)?|am i using) on ${driveEN}$`,
  ),
  new RegExp(
    `^how much (?:free )?(?:space|storage|disk space) does ${driveEN} have(?: left)?$`,
  ),
  new RegExp(`^how (?:full|big) is ${driveEN}$`),
  /^(?:hoeveel (?:vrije )?(?:schijfruimte|opslagruimte) (?:is er|heb ik)(?: nog)?(?: over| vrij| beschikbaar)?|how much (?:free )?disk space (?:do i have|is there|is left))$/,
];

const hostNL = "(?:deze|mijn|de) (?:computer|pc|laptop|mac)";
const hostEN = "(?:this|my|the) (?:computer|pc|laptop|mac)";
const system = [
  new RegExp(`^op welk (?:besturingssysteem|os) draai(?:t ${hostNL}| ik)$`),
  new RegExp(`^wat is het besturingssysteem van ${hostNL}$`),
  new RegExp(`^welk (?:besturingssysteem|os) draait ${hostNL}$`),
  new RegExp(
    `^hoeveel (?:gb )?(?:ram|werkgeheugen) (?:heb ik|heeft ${hostNL}|is er geïnstalleerd(?: op ${hostNL})?)$`,
  ),
  new RegExp(
    `^(?:welk (?:besturingssysteem|os)|welke (?:cpu-|processor|systeem)?architectuur) (?:gebruik ik|heeft ${hostNL}|draait er op ${hostNL}|draait op ${hostNL})$`,
  ),
  new RegExp(
    `^wat is (?:mijn |de )(?:os|besturingssysteem|(?:cpu-|processor|systeem)?architectuur)(?: van ${hostNL})?$`,
  ),
  new RegExp(
    `^how much (?:ram|memory) (?:do i have|does ${hostEN} have|is installed(?: on ${hostEN})?)$`,
  ),
  new RegExp(
    `^(?:what|which) (?:operating system|os|(?:cpu |processor |system )?architecture) (?:am i (?:running|using)|is (?:running )?on ${hostEN}|does ${hostEN} (?:have|use|run)|is ${hostEN} running)$`,
  ),
  new RegExp(
    `^(?:what is|what's) (?:my |the )(?:operating system|os|(?:cpu |processor |system )?architecture)(?: of ${hostEN})?$`,
  ),
  /^(?:wat zijn (?:de )?(?:specificaties|specs) van (?:mijn|deze) (?:computer|pc|laptop|mac)|what are my (?:computer |system |pc )?specs)$/,
];

export function systemIntent(
  question: string,
): "clock" | "storage" | "system" | undefined {
  if (question.length > 256) return;
  const q = question
    .trim()
    .toLowerCase()
    .replace(/[?!.]+$/u, "")
    .trim()
    .replace(/\s+/g, " ")
    .replace(/’/g, "'")
    .replace(
      /^(?:(?:kan|kun) je (?:mij |me )?(?:vertellen|zeggen) |(?:please |can you |could you )?tell me )/,
      "",
    );
  if (clock.some((pattern) => pattern.test(q))) return "clock";
  if (storage.some((pattern) => pattern.test(q))) return "storage";
  if (system.some((pattern) => pattern.test(q))) return "system";
}

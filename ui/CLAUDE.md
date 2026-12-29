# UI rules

## Alignment

- Elements on one row (button, note, input, icon, spinner, badge) are centred on the same horizontal line. Use `.app-inline` or `.vn-row`; a row of your own sets `align-items: center`. Never leave a row on the flex default (`stretch`), which puts text at the top beside a taller button.
- A note that does not fit beside its button goes on its own line below it, aligned with the button's left edge.
- Stacked blocks in a card share one left edge.
- Fields in a form line up in columns: labels on one line, inputs at the same height. Give a field the full row (`grid-column: 1 / -1`) when its label or help would otherwise wrap, and let the last field of a row fill the remaining width.

## Back button (fixed rule)

- A button that goes back sits at the right end of the title's row, never on a line of its own and never left of the title. Use `BackHead.svelte`; a header with more controls puts it last.
- Outside this rule: the scenario editor, whose bar starts with Back and then the scenario's name (maintainer's choice), the arrow of the app's top bar, and Back in the footer of a step-by-step wizard.

## Cards

- Related content sits in a card (`.vn-card`), not directly on the page's background; split it into several cards when it has several parts (what it is, what to do).

## AI colour

- Only the AI item of the left menu is jade, with the glow of the AI badge on a camera (`--ai`, `.app-rail__item--ai`). The AI page and its windows keep the common style and brand blue.

## Text

- Never cut words with an ellipsis. Reword or change the layout.
- An optional field says so in its placeholder, not in its label.

## Actions

- An important or irreversible action opens a modal that says exactly what happens and what is at risk, before anything is done.
- A button that only opens something is not named after the action inside it (“Error details” opens the report; “Copy report” copies it).

## Check

Look at every changed screen in the mock app (`pnpm dev:mock`) in Vietnamese, which runs longer than English, before calling it done.

## Optional questions

- Consent, tips and other questions that can wait appear as a small card in a corner that blocks nothing, not as a banner across every page.
- Say what it is for in plain words; leave mechanics (schedules, identifiers) to the privacy page.

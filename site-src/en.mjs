// The words of the landing pages, in English. id.mjs has the same keys.
// Commands and program output are not here: they are the same in every language and live in pages.mjs.
const REPO = 'https://github.com/kalfian/cinderseal'

export default {
  meta: {
    title: 'CinderSeal: your AI agent hands over a password without putting it in the chat',
    description:
      'Open source and self-hosted. An AI agent seals a secret from its source, and the chat gets only a link and a password that work once. You read it in your browser, then it burns.',
    imageAlt: 'A paper envelope closed with a red wax seal, beside the words: The password skips the chat.',
    howTitle: 'How CinderSeal works: what every place holds, step by step',
    howDescription:
      'From installing to burning: what your computers, the chat with its AI provider and the CinderSeal server hold after each step, and what is on the server’s disk.',
    setupTitle: 'Set up CinderSeal: the server and your AI agent',
    setupDescription:
      'Install the CinderSeal server with one compose file, then connect Claude Code, Antigravity CLI, Hermes Agent, Codex CLI or any agent with a shell.',
  },
  nav: {
    skip: 'Skip to content',
    label: 'Main',
    language: 'Language',
    use: 'In use',
    safe: 'Why it is safe',
    setup: 'Set up',
  },
  foot: {
    licence: `CinderSeal is free software under the <a href="${REPO}/blob/main/LICENSE">AGPL-3.0</a> licence.`,
    quiet: 'This page sets no cookies and loads nothing from other sites.',
    source: 'Source',
    how: 'How it works',
    setup: 'Set-up guide',
    threat: 'Threat model',
    security: 'Security policy',
    llms: 'llms.txt for agents',
  },
  cta: { install: 'Install it', source: 'Read the source', guide: 'The complete set-up guide', back: 'Back to the overview' },

  hero: {
    eyebrow: 'For everyone who lets an AI agent work on a server',
    h1: 'The password skips the chat.',
    lead: 'Ask an agent for a password today, and it lands in the chat history and at the AI provider. With CinderSeal the agent seals it where it is, and you read it once in your browser. The chat only ever holds a key that works once.',
  },
  film: {
    label: 'Film, 46 seconds, without sound: the same request to three agents. A description in words follows.',
    download: 'Download the film as MP4',
    play: 'Play the film',
    partsLabel: 'Parts of the film',
    parts: [
      ['An agent that prints it', 'You get it. So does the chat.'],
      ['A careful agent', 'Nothing leaks. You are stuck.'],
      ['With CinderSeal', 'You get it. The chat does not.'],
    ],
    scriptTitle: 'The film in words',
    scriptNote: '46 seconds, no sound. Three times the same request: “I need the staging database password.”',
    script: [
      [
        'An agent that prints it',
        'The agent runs <code>grep \'^DB_PASSWORD=\' .env</code>. The value leaves the file on the server and lands in the chat, twice: in the output of the command and in the answer, “Here it is”. From there it reaches the chat history, where it still is weeks later, and the AI provider, which receives every message. You have the password. So does everyone who can read the chat.',
      ],
      [
        'A careful agent',
        'The agent answers: “I will not print a password here. The chat would keep it. Please log in to the server and read it in .env yourself.” Nothing leaks, but now it is your job: get access to the server, log in over SSH, find the file and read it.',
      ],
      [
        'With CinderSeal',
        'The agent runs <code>grep \'^DB_PASSWORD=\' .env | cinderseal seal</code>. The value goes from the file straight into an envelope, turns into ciphertext on the way, and a wax seal closes it: encrypted on that machine, never printed. The program prints a link, a one-time password and “Opens 1 time(s) for users of this server”, and the agent passes both on. You open the link in your browser, logged in to your own CinderSeal server, and paste the one-time password. The seal breaks and the page shows <code>DB_PASSWORD=</code> with the real value, decrypted in your browser. After this one view the seal burns: the same link now shows “This seal cannot be opened”.',
      ],
      [
        'What each one has in the end',
        'You: the password, read once in your browser. The chat: a link and a password that open nothing any more. The CinderSeal server: ciphertext it could not read, erased after the burn.',
      ],
    ],
    honest: 'An animation of the real commands, their real output and the real page that opens a seal. “The real value” and “one-time password” stand in for strings that we do not want to show.',
  },
  facts: [
    ['Open source', 'AGPL-3.0, every line on GitHub'],
    ['Self-hosted', 'One small container on your own server'],
    ['End-to-end encrypted', 'The server stores what it cannot read'],
    ['No telemetry', 'No analytics, no requests to anyone else'],
  ],

  compare: {
    h2: 'Today you choose between a leak and a detour',
    lead: 'An agent on your server can reach the secret. The trouble is the way back to you.',
    cols: ['How the agent answers', 'Do you get the password?', 'What stays in the chat'],
    rows: [
      ['It prints the password', 'Yes', 'The password, for as long as the chat exists. The AI provider received it too.', 'bad'],
      ['It refuses, because it is careful', 'No. You log in over SSH and look for it yourself.', 'Nothing', 'meh'],
      ['It seals it with CinderSeal', 'Yes, once, in your browser', 'A link and a password that work once. Not the secret.', 'good'],
    ],
  },

  use: {
    h2: 'One command for the agent. One link for you.',
    lead: 'No new habit to learn. You ask as you always do, and the answer is a link.',
    steps: [
      {
        h: 'You ask. The agent seals.',
        p: 'The line goes from the file straight into the encryption, on the machine where the agent works. Nothing is printed except this:',
        after: 'The agent passes the link and the one-time password on to you.',
      },
      {
        h: 'You open the link.',
        p: 'In your browser, logged in to your own CinderSeal server. Paste the one-time password and break the seal.',
        alt: 'The page of CinderSeal that opens a seal: an envelope closed with a red wax seal, the title “Someone sealed this for you”, the notes “Burns in 23 hours” and “1 view left”, a filled password field and the button “Break the seal”.',
      },
      {
        h: 'You read it. Then it burns.',
        p: 'The browser decrypts it and shows it once. After that, the link and the password in the chat open nothing.',
        alt: 'The page after the seal was broken: a broken wax seal, the title “Seal opened”, the note “This is the last view”, and the decrypted text DB_PASSWORD=the real value with a button to copy it.',
      },
    ],
    key: 'one-time password',
    aside: 'It works the other way too. You seal an API key in the browser and give the agent the link and its password. The agent opens it on its machine, saves the key to a file and sees only the path.',
  },

  safe: {
    h2: 'The server keeps what it cannot read',
    lead: 'Encryption happens on the agent’s machine and in your browser. Reading a seal takes two things that are never on the server’s disk.',
    parts: [
      ['https://<wbr>seal.example.com<wbr>/s/ID', 'The server gets only this part of the link. It finds the encrypted file with it.'],
      ['#KEY', 'The rest of the link. Browsers do not send it to the server.'],
      ['+ password', 'A password for this seal alone. The server never gets it.'],
    ],
    points: [
      ['Sealed at the source', 'Text, files and file names are encrypted together before anything is uploaded. No command and no tool takes a secret as an argument or prints one.'],
      ['One view, counted once', 'By default a seal from an agent opens one time, within 24 hours, and only for people with an account on your server.'],
      ['Burned means erased', 'Salt and check hashes are erased at once, the encrypted content within about 16 minutes.'],
    ],
    more: 'See what every place holds, step by step',
    openH: 'Nothing about it is hidden',
    openLead: 'You should not have to take our word for it, so you do not have to.',
    open: [
      `<a href="${REPO}">The whole source</a> is public under AGPL-3.0, with the <a href="${REPO}/blob/main/docs/CRYPTO.md">encryption format</a> written down: AES-256-GCM, Argon2id, HKDF-SHA256.`,
      `The <a href="${REPO}/blob/main/docs/THREAT_MODEL.md">threat model</a> lists what it protects against and what it does not.`,
      'The app has no internet access, sends no telemetry, and runs in one container on your own server.',
      '<a href="#limits">The limits</a> are on this page, not in small print.',
    ],
    noticeH: 'CinderSeal is new and has had no independent security audit.',
    noticeP: `Read <a href="#limits">what you have to trust</a> and the <a href="${REPO}/blob/main/docs/THREAT_MODEL.md">threat model</a> before you rely on it.`,
    noticeLabel: 'Before you rely on it',
  },

  agents: {
    h2: 'Works with the agent you already use',
    lead: 'One program in a shell, or the same over MCP. It takes the secret from its source and prints only a link, a one-time password or a path.',
    listLabel: 'Agents',
    list: ['Claude Code', 'Antigravity CLI', 'Hermes Agent', 'Codex CLI', 'Any MCP client', 'Any agent with a shell'],
    commands: [
      ['Hand over a value that already exists', 'The line goes from the file straight into the encryption.'],
      ['Hand over files', 'Names and contents are encrypted together. The server sees neither.'],
      ['Create a new password', 'One copy goes into a new file, one into a seal. Neither is printed.'],
      ['Receive a secret from you', 'For a seal that you made in the browser. The agent reads its password from stdin and prints only the paths of the saved files.'],
    ],
  },

  people: {
    h2: 'People use it too, without any agent',
    p: [
      'Write a text or add files in the browser, choose when it burns and who may open it, and send the link. Everything is encrypted before it is uploaded.',
      'Send the password another way, for example by phone. For someone without an account, choose “Anyone with the link and password”.',
    ],
    list: ['Burns after 1 view, or any number you choose', 'Burns after 24 hours by default, 30 days at most', 'For anyone with link and password, or only for accounts on your server', 'English and Indonesian, light and dark'],
    alt: 'The New seal page of CinderSeal. A letter with a short text and two attached files on the left; on the right the burn rules: burn after 24 hours, view limit, and who can open it.',
  },

  limits: {
    h2: 'What you have to trust',
    lead: `CinderSeal does not protect you from these. The full list is in the <a href="${REPO}/blob/main/docs/THREAT_MODEL.md">threat model</a>.`,
    items: [
      ['The agent, and its computer', 'CinderSeal makes it unnecessary for an agent to read a secret, but an agent with access to the source can still print it. It runs as your user, so it can also read the file with your API token.'],
      ['The chat, until you open the seal', 'The chat holds the link and the one-time password, and so does the AI provider. Until the seal burns, someone who reads the chat and has an account on your server could open it first. So open it soon. If it has already burned when you get there, replace the secret.'],
      ['The chat together with the server’s disk', 'Link and password together are the complete key. Someone who has them and a copy of the server’s disk from while the seal existed can decrypt it even later. Snapshots of a disk or virtual machine can keep the encrypted content of burned seals.'],
      ['The server that delivers the page', 'Whoever controls the server can change the web page it delivers, and so catch a password typed there. They can also ignore the burn rules.'],
      ['Whoever opens a seal', 'The content is on their screen, clipboard and device. They can keep it.'],
      ['Administrators', 'They cannot read contents. They can burn seals, make a login-only seal public, and reset accounts.'],
      ['Our word, so far', `There has been no independent security audit. Please <a href="${REPO}/security/advisories/new">report vulnerabilities privately</a>.`],
    ],
  },

  setup: {
    h2: 'Running in minutes',
    lead: 'Two parts: one server that keeps the seals, and the program on each computer where an agent works. Replace <code>seal.example.com</code> with your own domain.',
    serverH: 'On your server',
    serverP: 'Once, with one compose file. The app keeps its data in SQLite and on local disk, has no internet access and sends no telemetry.',
    startH: 'Start the server',
    startP: 'You need a server with Docker and a domain that points to it. Put your own domain in the third line. Caddy, which is included, gets the HTTPS certificate.',
    proxy: `If you already run a reverse proxy, use <a href="${REPO}#behind-your-own-reverse-proxy">the other compose file</a>.`,
    adminH: 'Create the first administrator',
    adminP: 'The last command shows a one-time setup token. Open your domain in a browser and enter it.',
    agentH: 'In your AI agent',
    agentP: 'On the computer where the agent runs, as the user it runs as.',
    agentLlms: 'Agents can also read <code>https://seal.example.com/llms.txt</code>. Every CinderSeal server explains itself there.',
    // The short version on the first page
    shortGet: 'Get the program',
    shortGetP: (href) => `One file for your system, with a checksum. <a href="${href}">The download commands</a> are in the guide.`,
    shortLogin: 'Sign in once',
    shortLoginP: 'It asks for an API token from your server, and does not show it while you type.',
    shortConnect: 'Connect your agent',
    shortConnectP: (href) => `This is Claude Code. <a href="${href}">The other agents</a> take one line too, and an agent with a shell needs none.`,
    // The complete guide
    promptH: 'One prompt sets it all up',
    promptP: 'Paste this into your agent, with the address of your own server in place of the example. The agent installs the program and checks its checksum, connects its own MCP server and looks whether you are signed in. All that is left for you is <code>cinderseal login</code>, once per computer. Your own CinderSeal shows this prompt with the right address under Menu &gt; API &amp; integrations.',
    promptNote: 'The same prompt works in every agent: a second one finds the program and the sign-in, and only connects itself. The MCP tools appear after the agent restarts; the shell works at once. <code>cinderseal status</code> shows the version, the server and your user name, never the token. The automatic installation covers Linux and macOS. On Windows, download the program yourself.',
    promptOr: 'Or do it yourself, step by step:',
    getH: 'Get the program',
    getP: 'For Linux on a 64-bit Intel or AMD processor:',
    getOther: `For other systems, see <a href="${REPO}/releases">all downloads</a>. With Go: <code>go install github.com/kalfian/cinderseal/cmd/cinderseal@latest</code>`,
    getPath: 'If your terminal does not find <code>cinderseal</code> afterwards, add <code>~/.local/bin</code> to your <code>PATH</code>.',
    loginH: 'Sign in once',
    loginP: 'Run this yourself in a terminal, with the address of your server:',
    loginAsk: 'It asks for one thing and does not show it while you type:',
    loginToken: '<strong>An API token.</strong> Create it on your server, under Menu &gt; API &amp; integrations, with “Create and manage seals”. Add “Open login-only seals” if you will give the agent secrets too. The program checks it with the server and saves it in <code>~/.config/cinderseal/account</code>, as plain text that only your user can read.',
    loginFolder: 'It also creates the folder <code>~/received</code> for files that you send to the agent.',
    connectH: 'Connect your agent',
    connectP: 'Run the command for yours. An agent that uses a shell needs no connection: <code>cinderseal seal</code> works as soon as you have signed in.',
    untested: 'From its documentation. We have not tested it.',
    reload: 'In a chat that is already open, type <code>/reload mcp</code>.',
    another: 'Another agent',
    anotherP: `Any agent that can start a local MCP server will do. See <a href="${REPO}/blob/main/docs/MCP.md#connect-your-agent">how to connect it</a>.`,
    tokenNote: 'No agent has the token in its own configuration. It is only in <code>~/.config/cinderseal/account</code>. If you lose the computer, revoke the token in the same menu.',
    tryH: 'Try it',
    tryP: 'Ask your agent:',
    tryAsk: 'Make a new random password and give it to me with CinderSeal.',
    tryAfter: 'You get a link and a one-time password. Open the link, log in and paste the password.',
    pageH1: 'Set it up',
  },

  faq: {
    h2: 'Questions',
    items: [
      ['Does the AI provider see the password?', 'It sees everything in the conversation: the link and the one-time password of the seal, but not the secret. No CinderSeal tool or command prints the content or takes it as an argument. Opening a seal also needs an account on your server, and it opens once. An agent with access to the source could still print the secret itself.'],
      ['What if someone else opens the link first?', 'Then the seal has already burned when you open it, and that is your sign to replace the secret. By default only people with an account on your server can open a seal that an agent makes. So open it soon.'],
      ['Does my agent need MCP?', 'No. An agent with a shell can use the cinderseal program directly, once you have signed in with cinderseal login. For other clients there are two MCP servers: one on your CinderSeal server that lists, changes and burns seals, and a local one that can also create and open them.'],
      ['Can the CinderSeal server read my secrets?', 'It stores contents only as ciphertext, and the key stays after the # in the link, which browsers do not send. But the server also delivers the web page that does the encryption, so whoever controls the server could change that page and catch a password typed there. Run it yourself, or use one run by someone you trust.'],
      ['Can I use it without an AI agent?', 'Yes. People create and open seals in the browser, with their own limits on time and views. Every seal needs a password, best sent through a different channel than the link.'],
      ['Has it been audited?', 'No. CinderSeal is new and has had no independent security audit. The threat model lists what it protects against and what it does not.'],
      ['What does it cost?', 'Nothing. CinderSeal is free software under the AGPL-3.0 licence, and you run it on your own server.'],
    ],
  },

  closing: {
    h2: 'Next time, the agent hands you a link.',
    p: 'One compose file on your server, one program beside your agent. Free and open source.',
  },

  how: {
    h1: 'From installing to burning, with nothing hidden',
    lead: 'Six steps, and what each place holds after each one. <b class="bare">This mark</b> shows where a secret can be read. <b class="once">This mark</b> is the one-time password of a seal: a key that works once, and only together with the link.',
    cols: ['Step', 'Your computers', 'The chat and its AI provider', 'The CinderSeal server'],
    short: ['You', 'Chat', 'Server'],
    nothing: 'Nothing',
    rows: [
      {
        step: 'Install the server',
        what: 'You create accounts for the people who use it.',
        you: 'You choose a login password. The first administrator also needs a one-time token from the server log.',
        chat: '<span class="none">Nothing</span>',
        server: 'Your account. Of the login password, only an Argon2id hash.',
      },
      {
        step: 'Sign in, once',
        what: 'You run <code>cinderseal login</code> on the agent’s computer.',
        you: '<code>~/.config/<wbr>cinderseal/<wbr>account</code>: address and <b class="bare">API token</b>, as plain text that only your user can read. On Windows it is in <code>%LocalAppData%\\<wbr>cinderseal</code>, and as private as that folder.',
        chat: '<span class="none">Nothing</span>',
        server: 'Only a hash of the token.',
      },
      {
        step: 'The agent seals',
        what: 'You ask for a password. The agent runs <code>cinderseal seal</code>, or the same over MCP.',
        you: '<b class="bare">The password</b> goes from its source into the encryption, on this computer.',
        chat: 'Your request, the command, the link with its #KEY and the <b class="once">one-time password</b> of the seal. Not the secret.',
        server: '<span class="none">Nothing</span> yet',
      },
      {
        step: 'The server stores it',
        what: 'It receives the seal, already encrypted.',
        you: '<span class="none">Nothing</span> new',
        chat: 'Still the link and the <b class="once">one-time password</b>. Until you open the seal, someone who reads the chat and has an account on your server could open it first.',
        server: '<b>Unreadable:</b> the encrypted content, a salt and two check hashes.<br><b>Readable:</b> owner, label, access, size, times and views.<br>It also sees the IP address of everyone who connects, for its rate limits. The logs of a reverse proxy may keep it.',
      },
      {
        step: 'You open the link',
        what: 'You log in and paste the one-time password.',
        you: 'Your browser loads the page from the server, makes the key and decrypts. <b class="bare">The password</b> is on your screen.',
        chat: '<span class="none">Nothing</span> new',
        server: 'That the seal was opened, and when. Not the content. After 10 wrong passwords it locks the seal for 15 minutes.',
      },
      {
        step: 'It burns',
        what: 'After one view or 24 hours, unless you chose otherwise.',
        you: 'Only what you copied or saved.',
        chat: 'Link and password are still there. They open nothing. Only together with a copy of the server’s disk from before the burn could they still decrypt it.',
        server: 'Salt and hashes are erased at once, the encrypted content within about 16 minutes. Label, size, times, views and history stay for 30 days.',
      },
    ],
    aside: 'It works the other way too. You seal an API key in the browser and paste the link and its password into the chat. The agent opens it on its computer, saves the key to a file and sees only the path.',
    diskH: 'Step 4, up close: the server’s disk',
    diskBar: 'The server’s disk: /data',
    blobNote: 'The content, as one encrypted file',
    blobAfter: 'Text, files and file names are encrypted together, and the size is rounded up.',
    dbNote: 'The database row of this seal',
    row: [
      ['Owner', 'you'],
      ['Label', 'Staging database'],
      ['Who may open it', 'users of this server'],
      ['Size', '1 KiB'],
      ['Created, burns', 'today, tomorrow'],
      ['Views', '0 of 1'],
    ],
    salt: ['Salt', 'random bytes'],
    hashes: ['Two check hashes', 'SHA-256 hashes'],
    needsH: 'Reading it takes two things that are not on that disk',
    after: 'A stolen database or backup alone is not enough to read a seal: it also takes the link and the password. Someone who has all three, such as the chat and a copy of the disk from while the seal existed, can decrypt it even after it burned.',
    check: `<strong>Check it yourself:</strong> the <a href="${REPO}/blob/main/docs/CRYPTO.md">encryption format</a> (AES-256-GCM, Argon2id, HKDF-SHA256), the code that encrypts <a href="${REPO}/tree/main/client">on the agent’s computer</a> and <a href="${REPO}/tree/main/web/src/lib/crypto">in your browser</a>, and the <a href="${REPO}/blob/main/docs/THREAT_MODEL.md">threat model</a>.`,
    next: 'What you still have to trust',
  },
}

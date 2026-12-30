# 🖥️ The desktop app

A macOS app over the same docs folder, settings, Notion and share state as the terminal. Everything it does can also be done with `dgm` commands. To install it, see [Setup](setup.md#the-desktop-app-optional).

The left edge has a thin **rail** with the app's parts: **Docs**, **Plan review**, **Code review**, **Whiteboards**, **Terminal**, **Tickets** and **Browser** (⌘1 to ⌘7). Plan review holds the plans and docs your agents send you, split into **Open** (waiting for you, or being revised) and **Approved**, with dismissed ones folded away at the bottom. Each plan or doc is one row: rounds of the same plan are grouped under it (press › to list them), and the row opens the approved round, or the latest one while it's still open. Code review holds your projects (git repos or plain folders) and their changes. The sidebar next to it shows the part you picked. A badge on the rail counts what's waiting for you, and when an agent sends you a plan, a doc or code to review, the app switches to the right part by itself. Setup, Settings and Help sit at the bottom of the rail.

## Appearance

The app is dark by default, with the original look. **Settings → Appearance** changes it, and so does the **Appearance** step the first time you set up the app. Every change shows right away.

- **Light or dark:** choose one, or match your system.
- **Theme:** twelve sets of colors, each with a light and a dark version. Code in documents and diffs follows the theme. Beacon has the highest contrast.
- **Design:** the shape of buttons, fields, cards, lists, tabs, menus and tables. Classic is the original, and Folio, Index card, Marker and Pebble are the others.
- **Font:** five sets for headings, text and code. They come with the app, so nothing is downloaded.

**Use the original look** resets theme, design and font. Whiteboards only follow light and dark.

## Reading

- **File tree** (under **Docs**): every Markdown doc in the docs folder. ✓ means synced to Notion, ● changed since the last push, 🔗 shared by link. Filter with the box at the top.
- **Preview:** the rendered doc. It updates by itself when the doc is saved, by you or an agent.
- **Images:** click one to open it full size. Pinch or ⌘-scroll to zoom, drag to move, double-click to switch between fitted and actual size, and Esc to close. An image that's also a link opens the link; ⌥-click zooms it instead.
- **History:** every saved version of a doc, kept for you automatically. Open one to read it or compare it with the current doc. History starts when Dogumentor first opens a doc, and a version is saved each time the file changes while the app is running.
- **⋯** (at the right of the bar above the doc) holds the rest: open in your editor, reveal in Finder, open in Notion, and the publishing actions when the window is too narrow to show them.

## Publishing

- **Publish / Push** sends the doc to Notion, after showing what will change. See [Notion](notion.md).
- **Notion diff** compares the doc with what's on Notion, side by side.
- **Share link** turns the doc into a secret link. See [Sharing](sharing.md).

These buttons only show once Notion or GitHub is set up (or the doc is already published or shared). Until then, ⋯ → **Set up publishing…** explains how.

Every write goes through the same checks as the terminal commands, and the app refuses if the doc, the page or the share changed while you were looking.

## Reviewing

Comment on passages of a doc or a plan and send the comments to your coding agent.

1. Press **Review** on a doc (or open a plan an agent sent you, under **Plan review**).
2. Select text and press **Comment**. Comments stay pinned to their passage and are saved until you send them.
3. Add an overall note if you like, then **Request changes**. For a plan, **Approve** lets the agent start.

- **Images:** paste a screenshot into a comment, or press **Image** to pick files. The agent gets them with your comments.
- **Your comments** are listed in the review panel, where each can be edited or deleted; **Remove all** clears them (the overall note stays).
- **Send to** picks the agent: any agent, one that's connected, a recent agent session or an agent in Orca. A new session you haven't written in yet comes first, then the other agents that are open now. Sessions show their title, or your latest message when they have none, if the agent keeps one Dogumentor can read (otherwise "Untitled session"), with the folder, the agent and when they were last active. It also says how the review arrives: sessions marked "right away" get it at once (see [Agents](agents.md#reviews-that-arrive-right-away)).
- **History** sits next to your comments while you review, so you can look at earlier versions without leaving the review.
- **Revised plans** highlight what changed since the round you commented on. Alt+↑/↓ jumps between changes, and your earlier comments show whether their passage changed.
- **A doc you reviewed** shows the same highlights once the agent has edited it.

See [Agents](agents.md) to connect an agent.

## Code review

Review your code changes before a pull request exists, or bring in the comments reviewers left on one, and send them to your agent.

1. In **Code review** (on the rail), press **+** next to **Projects** and pick a repo, a project folder that isn't a git repo, or a folder of repos: Dogumentor finds the repos inside it and you tick the ones you want. Projects your agents worked in recently show under **Suggested**.
2. Open a repo. It's compared with its **base branch**, the way a pull request is: your commits, uncommitted edits and new files.
   - Which base is used is shown next to the branch, with the reason. The open pull request's base comes first, then the base you picked for this branch, then the rules under **Settings**, then the default branch.
   - Pick another base in the list; it's remembered for the branch.
3. Scroll through the changed files, or pick one in the file tree.
4. Hover a line number and click **+** to comment. Select several lines first to comment on all of them. Paste a screenshot into the comment, or press **Image**, to attach images. The bin next to a comment deletes it; **N comments** at the bottom opens the list of all your comments, where you can edit or delete each one, or **Remove all**.
5. **With an open pull request:** reviewers' comments show between the lines, marked resolved or outdated. Tick **Include in my review** for the ones to pass on, and the review summaries in the file list.
6. Click **Send my comments…**, which shows once you've written a comment. **Request changes** then sends everything to the agent you pick in **Send to**, each comment with its file, lines and code.

When an agent asks for a code review itself (`review_code`), the app opens it and says that the agent is waiting. Comment as usual, or click **Answer the agent…** and pick **Looks good**. After the agent's fix, files show **Changed since your review**, so you can see just what it changed.

### Component previews

Changed Vue and React components get **Generate preview** in their file header. It shows the old and the new version side by side, each running for real: Dogumentor builds them with your project's own Vite or Nuxt and its installed packages. No agent is involved, and nothing is written to your repo. The first preview of an app takes a few seconds to start.

- **What can be previewed:** `.vue`, `.jsx` and `.tsx` files that a Vite or Nuxt app in the repo builds, also in a shared package the app uses. React Native components work too; see below. Other UI files say **No preview**; hover it for the reason. Plain `.html` files show as they are.
- **Packages:** a preview needs the project's packages. When they're missing, as in a pull request you've just imported, **Generate preview** shows the install command and where it runs. Choose **Install packages** to run it, and the preview opens when it's done. It runs in your own shell, so your registry tokens apply. In a pnpm workspace, only the app and the packages it uses are installed. If the lock file changes later, you're asked to update.
- **Changed packages:** when a change adds, updates or removes a package the component uses, each version runs with its own. The new version opens right away. For the old one, **Download** gets the code and packages from before the change into Dogumentor's own folder, so your project isn't touched. The side panel lists what differs. **Use the new packages** skips the download and shows the old code with today's packages. Old versions are removed after two weeks without use.
- **Node:** previews and installs use the Node your project asks for. If the app's Nuxt or Vite doesn't run on that version, they use the newest installed one it does run on (from nvm, fnm or Volta), and the preview's note says so.
- **Several components in one file** show as tabs.
- **Width and theme:** 360, 768 or 1280 px, or fit to the window; light, dark or the app's default. Hover, clicks and inputs work.
- **Props:** the side panel lists the component's props, read from its types. Required ones start with a sample value; change any of them and both versions update. If nothing shows, **Configure preview inputs** helps you find values that render something.
- **Cases** are states you want to come back to, such as "empty" or "long name". Each has its own props and route. **Record clicks** adds the clicks that lead to a state, such as an open menu. Cases are saved for the next time.
- **Data:** a preview doesn't call your backend. Requests with a type in the code get a sample answer, and others an empty one, so parts that need real data may look empty.
- **Environment variables:** Dogumentor doesn't read your `.env` files. It sees in the code which variables a component uses, and asks for the ones that aren't set. Type values, or choose **Use sample values**, which also fills in later ones if the preview fails without them. Your answers are remembered for the app, except anything that looks like a key, token or password: that's forgotten when you close the preview. **Environment variables** in the side panel opens the dialog again. If the app has a `.env.example` (or `.env.sample`, `.env.template`, `.env.dist`), its values are used for what you leave out, and the preview's note says so. If a part of the app still can't start, the component is shown anyway and the side panel says what failed. A project whose own config opens a `.env` file still does so.
- **Setup file:** components often need something around them, such as providers, plugins or a container with a width. Dogumentor writes a first version from your app's entry file and keeps it in its own folder. If a component doesn't render as it does in the app, **Edit** the file, or choose **Write with agent** to have an agent do it. If the app sets its theme as it runs, so fonts or colors are missing in the preview, the side panel lists the CSS variables that need setting. Imported pull requests use the same setup file as their project.
- **Accessibility:** each preview is checked too; see below.

#### React Native

`.tsx` and `.jsx` components in a React Native app, or in a package it uses, are drawn as their web version (with `react-native-web`). You don't need a simulator, and the project's packages don't have to be installed. Sizes, fonts and shadows can differ a little from a phone.

- **First time:** Dogumentor asks before it downloads its build tools and the packages the component needs, in the versions from your lock file. They go in Dogumentor's own folder, never in your repo. Private packages use your existing npm login.
- **Phone:** choose **iPhone**, **Android** or **Small Android**. This sets the width and which platform's code is used.
- **Brands and countries:** if a variable decides which brand or country the app shows, change it under **Environment variables**. Dogumentor suggests the values it finds in the code.
- **Placeholders:** parts that only work on a phone, such as video, maps and the camera, show as a striped box. The side panel lists what was replaced.
- **Accessibility:** the web version is checked with React Native's own settings, such as `accessibilityRole` and `accessibilityLabel`, plus the size of touch areas. Test with VoiceOver and TalkBack on a phone as well.
- **Not supported:** NativeWind styles, and components in plain `.js` files. Components that need live data may stay empty until you fill in their props or edit the setup file.

### Accessibility

UI files are checked in two ways, and the file's header sums both up in one indicator: a spinner while a check runs, ✓ when nothing was found, or the number of problems (red when some are new). Hover it for both parts; click it for the details.

- **In the code,** always, without a preview or an agent: images without `alt`, clicks the keyboard can't reach, fields without a label, buttons and links without a name, unknown roles and ARIA attributes, positive `tabindex`, `autofocus`, and focusable elements hidden with `aria-hidden`. In React Native: things you can press without a role or a name, inputs and images without a label, unknown roles, and states that aren't announced. Only changed lines count. Values from code (`:alt="user.name"`) count as present. Each problem shows its line, with **Comment** to put it in your review.
- **In the preview,** with your project's real CSS: axe-core, plus a few rules of Dogumentor's own, checks the component in every case, at the width you're looking at (tick **Every width** for 360, 768 and 1280 px). This adds what the code can't show, such as contrast, target size and names worked out from the final markup. The old version is only checked when the new one has problems, to tell new problems from ones that were there before.
- **While the preview is open:** one check runs at a time, and the header shows its progress. Closing the preview stops its checks and, a few seconds later, the preview server; the next preview starts a new one.
- **Results are kept** until the file, the preview or your accessibility settings change, also across restarts. They're cleared when you send the project's review, and after 30 days.

In the preview's **Accessibility** panel:
- **Rules that failed** lists every rule that found something, new or not, with a link to what it means.
- **Show** on a problem switches the preview to the case and width it was found in and outlines it in red.
- **Watch** (while checking) and **Replay** (afterwards) open the check viewer: the page part by part, with the part being checked outlined in blue and problems in red. Click any element, in the page or the list, to see every rule it was checked against and how it came out; elements no rule applies to say so.

Under **Settings → Accessibility**, pick the WCAG version and level, turn on best-practice or experimental axe rules, choose whether previews are checked when they open and whether problems from before the change are shown, and set any of the rules (axe-core's and Dogumentor's) to off, note or warning.

Not checked automatically: focus order and what a screen reader announces. Check those by hand with the keyboard and VoiceOver.

### Review requests

**Review requests** sits above **Projects** in Code review. It lists the pull requests that ask you for a review, so you can review them in Dogumentor, with an agent's help if you like.

- **It needs the GitHub CLI.** Review requests, importing pull requests and agent PR reviews work only through the `gh` CLI. A `GITHUB_TOKEN` isn't enough, even though sharing by link works with one. Install it with `brew install gh`, then run `gh auth login`. Until then the section says **Needs the GitHub CLI** and nothing is checked, so you get no errors. **Settings → Review requests → Check again** looks again. The app also looks at launch, and again whenever GitHub refuses its login.
- **Only the repos and branches you choose.** In **Settings → Review requests**, add repos as `owner/name` (your projects' repos are offered). For each repo you can list the branches its PRs are to be merged into, such as `main` or `release/*`. Leave them empty for every PR. Nothing is checked until you add a repo.
- **Checked every few minutes** (10 by default; set it in Settings). A new request shows here and, unless you turn it off, as a desktop notification. Clicking the notification opens it. **Send a test** checks that notifications reach you. macOS asks once whether Dogumentor may send them.
- **Not opened yet:** a blue dot and a bold title mark requests you haven't opened in Dogumentor. They come first, and the number on the **Code review** icon counts them. Hover the icon to see what the number stands for.
- **Import a pull request** by clicking it, or with the import button next to the heading (paste a link or `owner/name#123`). Dogumentor checks it out in a worktree of its own, made from your local clone under Projects, so your own checkout and uncommitted work aren't touched. It's then compared with the branch it's to be merged into, and reviewers' comments show between the lines as usual. **Update to latest commit** fetches it again, and **Remove worktree** deletes the worktree.

### Agent review

**Agent review** in the code review header opens a panel where an agent reviews the changes. It works for an imported pull request or for any branch.

1. **Start review** first runs Dogumentor's own checks on the added lines (leftover debug output, focused tests, conflict markers, things that look like secrets, `.env` files, switched-off type or lint checks, new TODOs, a manifest changed without its lock file, code without tests, and accessibility problems in UI files). Add anything the agent should focus on, and pick a running session or an agent in Orca. **Copy the request** lets you paste it into any agent. Pick a session that didn't write the code, since an agent easily misses its own mistakes. Sessions that work in the same repo, and so may be the author, are marked in the list, and Dogumentor warns you when you pick one.
2. Dogumentor prepares a **context folder** for the agent:
   - **The files:** which files to review, and the ones left out (lock files, snapshots, minified, generated and binary files).
   - **Review instructions:** `.github/copilot-instructions.md`, `.github/instructions/*.instructions.md` with the paths in their `applyTo`, `CONTRIBUTING.md`, and the agents' instruction files at the repo root and in the changed files' folders. They're taken from the base branch, so a pull request can't change the rules it's reviewed by.
   - **For a pull request:** its description, earlier comments with the status of each discussion, and the CI results.
   - **Your instructions** for the repo, if you set them (see below).
   - **Earlier reviews of the branch:** what they found, and what you decided.
3. **Progress** shows which phase the agent is in: reading instructions, review in progress (with how many files it has covered), summarizing the verdict, and done.
4. The agent first calls `start_review`, which hands it every instruction in the order to follow them: your note for this review, your instructions for the repo, what you decided in earlier reviews of the branch, then the repo's own files and Dogumentor's **review guide** together. The repo's files add what's specific to the project, and the guide covers the rest. If those two contradict each other, the repo's files decide what the code should look like, and the guide decides how to review and report. The panel shows the step it's on and each check it reports; if it reports nothing for a while, the panel says so. By the guide:
   - every file to review ends up reviewed, or skipped with a reason
   - bugs come first
   - only problems it's certain of
   - nothing people already raised
   - failed checks are explained when the change caused them
   - nothing is changed or posted

   You don't have to wait in its chat.
5. **What the agent checked** grows as it works. Hover a step for what it checked, why and how, and click it to jump to the file.
6. **The verdict** has:
   - **A recommendation:** approve, approve with suggestions, needs a closer look, or changes needed.
   - **Reviewed by its author**, if the agent says it wrote some of the changes itself.
   - **An overview** of what the change does.
   - **The risk** (low, medium or high), with its reason.
   - **The findings.** Each has a severity (critical to low), the lines it's about highlighted, why it matters, when it goes wrong and how to fix it. Findings outside the changed lines are marked.
   - **Coverage:** how many files were reviewed, and any skipped with why.
   - **The agent's call** on each of Dogumentor's own checks.
   A finished review you haven't opened yet counts on **Code review** in the rail and has a dot on its project or pull request. Click that to open the review. If Dogumentor isn't in front, you also get a desktop notification, unless you turned off notifications in **Settings → Terminal**. An agent in one of Dogumentor's terminals isn't marked as done there when all it did was finish a review.
7. **Apply change** on a suggested fix writes it into the worktree and shows the file with the change highlighted. Pick **Looks right**, or **Undo**. An applied fix resolves its finding. Findings without a ready-made change say why, and have **Ask an agent to fix…** instead: it sends the finding to a session you pick, with a note if you like. When the agent is done, choose **Review the changes**.
8. **Resolve** a finding when you're done with it. The arrow next to it has **Resolve with comment** and **Resolve as not needed**. A critical or high finding needs a comment, unless you applied its suggested fix. After a comment, Dogumentor asks whether to add your explanation to the repo's review instructions, so agents don't report the same thing again. You choose what the rule covers (only this problem, or for example all accessibility problems) and where (the file, its folder, the app or the whole repo), and see exactly where the text goes before anything is saved. If the repo has no instructions yet, Dogumentor offers to create them on top of its review guide. **Edit rule** changes a rule you added. **Reopen** brings a finding back; its rule stays until you remove it, and resolving with a new comment updates it.
9. **For a person to check** lists what the agent couldn't confirm itself. Tick each one when you've checked it. Unticked checks stay in later reviews of the branch, also when the agent recommends approval.
10. **Copy summary**, once approval is recommended, copies the review as Markdown to paste into the pull request yourself. Resolved findings are left out. Nothing is posted on GitHub.

**Where the review stands:** each branch has one ongoing review. The card at the top of the panel shows its status and the next step:

| Status | What it means | Next step |
|---|---|---|
| **Findings left** | Some findings aren't resolved yet | **Next finding** jumps to the next one |
| **Checks left for you** | The agent said "needs a closer look", and its checks aren't ticked yet | Tick them in the list below the card |
| **Files changed since the review** | You changed code the agent hasn't seen | **Review the changes** |
| **Approval recommended** | Nothing is left to deal with, and nothing has changed since | **Copy summary** |

- **The approval is recorded** for exactly that version of the code. Open the panel again without changing anything, and it still recommends approval, with no new review needed. **Review again anyway** starts one if you want it.
- **What counts as a change:** any edit to a reviewed file, or a new changed file. Fixes you apply from the review don't count, and neither does committing.
- **Review the changes** sends only the files that changed. Open findings in the other files stay in the list. **Review everything again** sends all files.
- **The agent knows the history.** It gets the earlier findings with your comments, and is told not to report the resolved ones again unless the code has changed so that your reason no longer holds.

**Your instructions for a repo:** in **Settings → Code review**, each repo has **Agent review instructions** (also reachable from the Agent review panel). **Build from the template** asks about the project, what matters most, security and privacy, conventions, accessibility, performance, tests, areas that need extra care, what not to report, and what should block a merge. Each field says how it changes the review. Dogumentor fills its template with your answers, and you can edit the result under **Active instructions**. They're kept per GitHub repo (`~/.config/dogumentor/review/repos/`), so a project and the pull requests you import from it share them, and they come before the repo's own instruction files and the review guide.

**Change how agents review** in **Settings → Review requests → Customize the guide**. It makes your own copy of the guide (`~/.config/dogumentor/review/code-review.md`) and opens it. Agents get your copy from then on, and **Use the bundled guide** goes back. Keep the verdict's field names, since Dogumentor checks the verdict against them.

### Folders that aren't git repos

A plain project folder has no base branch to compare with, so Dogumentor compares it with a **snapshot** of its files instead:

- The snapshot is taken by itself when you add the folder, and again when you approve a plan an agent made for it. The review then shows exactly what changed since.
- **New snapshot** at the top makes the current files the new starting point.
- Hidden folders, `node_modules`, build output and anything in a `.gitignore` or `.dogumentorignore` are skipped. Folders with more than 5,000 files (or 100 MB) can't be tracked.
- Branches, pull requests and base-branch rules don't apply, so they're hidden.

Snapshots are kept in `~/.config/dogumentor/snapshots/`.

Nothing is written to the repo or to GitHub: the review only reads. Your choices are stored in `~/.config/dogumentor/settings.json`, and a branch's base in the repo's local git config.

## Whiteboards

**Whiteboards** in the rail (⌘4) holds Excalidraw boards that you and your agents both draw on.

- **New whiteboard** opens a blank board. Until you **Save** it to the docs folder, it's a draft: kept as you draw, also across restarts, and listed under **Unsaved** for 30 days after you last open it.
- **Saved boards** are `.excalidraw` files in the docs folder, next to your docs, so they also open in excalidraw.com and other Excalidraw tools. Changes save by themselves.
- **Mermaid:** the toolbar's extra tools include **Mermaid to Excalidraw**, which turns a flowchart, sequence or class diagram into shapes you can edit.
- **Export** as PNG (also transparent, dark or at 2×), SVG or an `.excalidraw` file, or copy the board as an image.
- **Add to doc** puts an image of the board in a doc (PNG works in Notion), in the folder named after the doc. The image is exported again when the board changes, so the doc, its Notion page and its shared link stay current.
- **Send to agent** gives the board to an agent session with a note, such as "tidy this up" or "turn this into a plan". It arrives the same way reviews do.
- **Agents** can make boards, from Mermaid or from shapes, and look at and change them (see [Agents](agents.md#the-mcp-server)). If you have the board open, their changes show up as they make them and merge with yours; an agent's change is only turned back when you changed the same shapes since it last looked. They can only change boards made through Dogumentor, and can open a board (or a doc) in the app when they have something for you to look at.
- Everything stays on your computer: the editor and its fonts are part of the app, and Excalidraw's sharing and collaboration links are off.

## Terminal

**Terminal** in the rail (⌘5) runs your own shell inside the app. Start an agent in it and Dogumentor follows along: the list shows whether each agent is working, waiting for you or done.

- **All agents** (⌘E) shows a card for each agent, with its project, how long the turn has taken and its last lines. Answer a question or send a message from the card.
- **Changes** beside the terminal lists the project's changed files while the agent works. Open one to see its diff, and comment on a line to send the comment straight to that agent. If the agent is busy, the comment waits until it's done.
- **Follow** in **Changes** moves along with the agent: it opens the file the agent reads or edits, scrolls to the lines, and says what the agent is doing, such as running a command. Scroll, click in the code or open a file yourself and it pauses; **Resume** goes back to the agent. It's off until you turn it on.
   - Reads and commands show for [agents that report their steps](agents.md#following-an-agent-in-the-terminal). For other agents, and for subagents, it follows the files that change.
   - Files outside the project and `.env` files are never opened. A `.env` file's name can still show as what the agent is reading.
- **Links:** point at a file, ticket, pull request or doc in the output to see what it is, and ⌘-click to open it. A changed file opens its diff in **Changes**; other files open in your editor, and so does any file with ⇧⌘-click.
- **Mini terminal** (⌘J) keeps a small terminal in view while you read or review. Drag it by its handle, or move it with the arrow keys.
- **Drag** a doc, a whiteboard or a finding from an agent review onto a terminal to give it to the agent. Hold it over **Terminal** in the rail to get there. A doc's **More** menu has **Add to the terminal**, which does the same. Docs and whiteboards wait in a row under the terminal, and their paths are added to your next prompt when you press Enter. A finding, or anything you drop on a plain shell, is typed in for you to send.
- **Paste** (⌘V) a file copied in Finder, or a picture such as a screenshot, and it joins the same row. A file dropped from Finder does too. A pasted picture is saved on your computer for a week, so the agent can read it.
- **Saved prompts** puts a prompt you use often in the terminal, with `{project}`, `{branch}` and `{ticket}` filled in. **Edit prompts…** changes the list.
- **Your prompts:** each prompt you send gets a mark in the scrollbar. Jump between them with ⌘↑ and ⌘↓, or pick one from the list button.
- **Save output:** select some output and choose **Save the selected output as a doc**. It becomes a new doc, or goes at the end of one about the same ticket if that doc was made through Dogumentor. Check it for passwords and keys first.
- **Colors:** each project has its own color, on its terminals in the list and around the terminal. The glow pulses while the agent works, turns yellow when it needs you and green when it's done. With reduced motion on, it stays still. Turn it off in **Settings → Terminal**, where you also pick the look, font size and shell.

## Tickets

**Tickets** in the rail (⌘6) shows your open Jira tickets and the boards you follow, sends tickets to an agent, and shows how far the work is. It needs Jira Cloud.

1. Press **Sign in with Atlassian** and approve Dogumentor in your browser. Your agents need no Jira access of their own. Dogumentor only asks to read, and the login is kept in your system's keychain.
2. Open a ticket to read it, with its comments, related tickets, and the docs, branches and terminals about it on your computer. Or tick several in the list.
3. Pick what the agent should do:
   - **Investigate:** finds out what the ticket is about in the code, and changes nothing. It can write the findings as a doc.
   - **Plan:** writes a plan and sends it to **Plan review**.
   - **Work on it:** makes the change. It doesn't commit or push unless you ask.
4. Pick the project and the agent: a new one in the terminal, or one that's already open. **Copy the request** gives you the text for any other agent.

When the agent works on a ticket, you also pick where:

| Where | What happens |
|---|---|
| **New worktree** | A new branch in a folder of its own. Your checkout stays as it is, but packages have to be installed again. |
| **New branch** | The project's own folder switches to a new branch. For repos that don't work well with worktrees. Commit or stash your changes first. |
| **Current branch** | The agent works in the project as it is now. |

**What happens** in the dialog says what your choices lead to before you send. An agent in one of Dogumentor's terminals then opens in the mini terminal, so you can follow it and answer. In the list, the ticket shows whether that agent is working, waiting for you or done; click that to see its terminal again.

With several tickets, each can get its own new agent, or one agent gets them all. Agents that work at the same time get a worktree each. Remove a worktree from the ticket's page when you're done with it; its branch stays.

The agent gets a copy of the tickets as they were when you sent them.

### Boards

Press **Follow a board…** in the sidebar and pick your team's board. You can follow up to 8. Each one adds:

- **Sprint:** everyone's tickets in the sprint that's going on, finished ones too. Filter them by assignee, or pick **Unassigned**. For a Kanban board this shows what's on the board, and there's no separate backlog.
- **Backlog:** the open tickets that aren't in the sprint, in the same order as in Jira, so what's moved to the top there is at the top here too. Search it, filter it by assignee, status, type, priority, label or epic, or sort it another way. Finished tickets are left out, and so are those whose pull request is merged; **Show merged** brings the merged ones back. A ticket number finds that ticket even if it isn't in the backlog.

### Progress

A ticket shows the furthest step of its work: **Started**, **Has changes**, **Reviewed**, **PR open**, **Changes requested**, **PR approved** or **Merged into** a branch. Press a pull request to open it on GitHub. The ticket's page lists every step.

Dogumentor remembers which branch a ticket was sent to, and finds the pull request of that branch itself. If the agent worked on the main branch, it looks for a pull request with the ticket number in its title or branch name. For tickets you haven't sent, it looks for a branch on your computer with the ticket number in its name, and then at the pull requests Jira knows about. If it follows the wrong branch, press the pencil next to the branch and pick another one.

Progress never changes the ticket's status in Jira.

### Changing tickets

You can change some things without opening Jira:

- **Assign me**, on tickets that nobody has
- the status
- labels
- story points and completed story points, when one of your boards uses them

The first time, Dogumentor asks you to sign in to Atlassian again and allow changes. Atlassian's permission covers changes to Jira in general, but Dogumentor only makes the ones above, and only when you press something that says so. Agents don't get this access. To go back to reading only, sign out of Jira and sign in again.

When Jira asks for the completed story points along with a status, Dogumentor asks for them too. A status that needs something else, such as a resolution, has to be set in Jira.

## Browser

**Browser** in the rail (⌘7) shows your projects as they run. You can comment on what you see and send the comments to an agent. It needs Chrome, Edge, Brave or Chromium on your computer, and has its own profile, apart from the one you browse with.

- **Open a page:** type an address or just a port, such as `3000`, or pick a server under **Running now**. That list has the servers that run in your projects and other folders, also those started outside Dogumentor. Servers in Docker aren't listed; type their port.
- **Start a dev server:** pick a project, and a branch if it has worktrees. **Script** lists the scripts in its `package.json` files that look like dev servers. You can change the command, or type any other. It runs in a new terminal, and the page opens when the server answers. Dogumentor remembers the last command for each project.
- **Servers** beside the address shows the same list while a page is open. The terminal button shows a server's output. **Stop** ends a server you started here and closes its terminal. Quitting Dogumentor stops it too, after asking.
- **Comment:** press **Pick element** and click a part of the page, or **Select area** and drag over it. Write what should change, then **Send to an agent**. It gets each comment with a picture, the address and what's known about the element, such as its component and file.
- **Right-click** a page for its menu, with **Open in your usual browser**.

Agents can use the page too, see [The browser](agents.md#the-browser).

## Settings

A code review compares your branch with the branch it will be merged into. Dogumentor works that out by itself: the pull request's target branch, then a base you picked earlier for the branch, then the rules in **Settings**, then the repo's main branch.

Rules are only needed in repos where different kinds of branches merge into different places. For example, where hotfix branches merge into `release`: "branch name contains `hotfix` → compare with `release`". **Suggest rules** proposes them from the repo's merged pull requests.

## Setup and help

- **First start:** a short setup chooses the docs folder, installs the `dgm` command from the app, connects your agents and explains publishing. Run it again from **Settings → General → Run setup again**.
- **Updates:** when a new release is out, **Update to v…** appears at the top of the window and installs it, `dgm` included. **Settings → Updates** checks right away.
- **Setup** shows the same checks as `dgm doctor`, installs or updates `dgm`, and connects agents with one click: their instructions, tools and hooks. Each agent shows what it gets, as in [Agents](agents.md).
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

package sdlcerr

import "fmt"

// The catalogue. Every failure a user can read is registered here, once.
//
// Codes are API. Once published, a code's meaning does not change, and a code is
// never reused for a second condition. To retire one, delete its entry here and
// mark its section in docs/troubleshooting.md with a leading **Retired.** — that
// page is the permanent registry, so a reader who finds the code in an old log
// still lands on what it meant. A test asserts the three halves of that rule:
// every live code has a heading, every heading is live or marked retired, and no
// live code is marked retired.
var (
	NotAGitRepo = register("SDLC-E0001",
		`run "git init" first, or change to a directory inside your repository`)

	NotInitialised = register("SDLC-E0002",
		`if you want the loop in this repository, run "sdlc init" in its root yourself`)

	AlreadyInitialised = register("SDLC-E0003",
		`edit .sdlc/config.json directly, or run "sdlc init --force" to overwrite it`)

	ConfigUnreadable = register("SDLC-E0004",
		`fix the JSON in .sdlc/config.json, or delete it and run "sdlc init" again`)

	StateUnreadable = register("SDLC-E0005",
		`run "sdlc doctor", which names every file it cannot read; restore a committed one from git, or fix its permissions — and if sdlc left it that way, open an issue at https://github.com/bbsnly/sdlc/issues`)

	StateUnwritable = register("SDLC-E0006",
		`check that you can write to .sdlc/ and that the disk is not full`)

	BacklogMissing = register("SDLC-E0007",
		`run "sdlc init" to create the backlog, or point backlog.path in .sdlc/config.json at the file you use`)

	BacklogUnreadable = register("SDLC-E0008",
		`fix the JSON in your backlog file — every story needs an "id", a "title" and a "status" from the schema`)

	StoryNotFound = register("SDLC-E0009",
		`run "sdlc story list" to see the ids you can use`)

	NoRunnableStory = register("SDLC-E0010",
		`add the next story, or unblock one — "sdlc story list" shows each story's status and what any blocked one is waiting on`)

	NoActiveIteration = register("SDLC-E0011",
		`a person runs "sdlc start", or types /sdlc:next in Claude Code, to begin an iteration on the next story`)

	IterationAlreadyActive = register("SDLC-E0012",
		`finish the current story, or run "sdlc stop" to end the iteration without recording a result`)

	StoryAlreadyFinished = register("SDLC-E0033",
		`record a gate as failed to reopen it — "sdlc gate code_review fail --story ID --note ..." says on the record why the work came back`)

	BadArgument = register("SDLC-E0034",
		`check the flag's value — "sdlc <command> --help" says what it takes`)

	NothingToApprove = register("SDLC-E0035",
		`only a story handed to a person with "sdlc escalate" waits for a decision — "sdlc status" shows which stories are waiting`)

	AwaitingPerson = register("SDLC-E0036",
		`a person decides first, in Claude Code or in their own terminal: "/sdlc:approve <ID>", or "sdlc approve <ID>", or "sdlc approve <ID> --reject ..." to send the work back`)

	// ApprovalRequired says what a person types, and apart from it, last, what
	// an assistant does. The assistant's sentence is the same words as cli's
	// assistantHandsOver (internal/cli/commitcover.go), which the stop's own
	// fixes for this code end with: sdlcerr cannot import cli, so the two are
	// kept together by hand.
	ApprovalRequired = register("SDLC-E0037",
		`a person reads the work and answers with "/sdlc:approve <ID>", or "sdlc approve <ID>", typing the first in Claude Code or running the second in their own terminal; once they have, the session commits the work they approved. A rebase that leaves the story's own change line for line the one a person approved keeps that approval, so this asks only for work that changed since. An assistant does not answer for them: it hands the story to a person with "sdlc escalate pre_commit_approval --message 'ready for a person to approve before it is committed'" and stops`)

	NotOnTrunk = register("SDLC-E0038",
		`switch to the branch named by git.trunk_branch in .sdlc/config.json, then start again`)

	UncommittedWork = register("SDLC-E0039",
		`commit it, stash it, or discard it, then start again — the loop's own files under .sdlc/ and the backlog do not count`)

	TrunkBehind = register("SDLC-E0040",
		`bring trunk up to date — "git pull --rebase" — then start again`)

	TrunkBroken = register("SDLC-E0041",
		`fix trunk, or revert what broke it, then start again — commands.smoke in .sdlc/config.json is the check that failed`)

	UnfrozenTests = register("SDLC-E0043",
		`remove the test files the freeze does not hold, or have a person run "/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal and freeze again, so they are frozen with the rest; where the story waits for a person, they answer and lift the freeze in one act with "/sdlc:approve <ID> --unfreeze --reason ...", or "sdlc approve <ID> --unfreeze --reason ...". In a story's own worktree a test file that only trunk changed since the story was cut is not held against the story, and one of trunk's that the story changed or took away is put back as trunk has it: an unfreeze does not clear one the story renamed or took away, as the freeze holds only the files the worktree has, so restore it from trunk. An assistant does not lift the freeze: it hands the story to a person with "sdlc escalate" and stops`)

	NoAcceptanceCriteria = register("SDLC-E0044",
		`write the story's acceptance_criteria in the backlog, each an observable behaviour — or record "sdlc gate dor fail" and hand the question to a person with "sdlc escalate spec_unclear --message ..."`)

	UnknownGate = register("SDLC-E0013",
		`run "sdlc gate --help" to see the gate names this version knows`)

	UnknownGateStatus = register("SDLC-E0014",
		`use one of: pass, fail, pending`)

	UnknownArtifact = register("SDLC-E0016",
		`run "sdlc artifact list" to see what this version can store`)

	EmptyArtifact = register("SDLC-E0017",
		`pipe the document in, or pass --file with a path that has something in it`)

	ArtifactUnreadable = register("SDLC-E0018",
		`check the path given to --file, or pipe the document in instead`)

	AlreadyFrozen = register("SDLC-E0022",
		`if the tests really have to change, run "/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in your own terminal first`)

	NotFrozen = register("SDLC-E0023",
		`run "sdlc freeze" once the acceptance tests are written and failing`)

	NoTestsFound = register("SDLC-E0024",
		`write the acceptance tests first, or widen paths.tests in .sdlc/config.json so it finds them`)

	FreezeBroken = register("SDLC-E0025",
		`restore the frozen tests as they were frozen, or have a person run "/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal and freeze again, so the change is on the record; where the story waits for a person, they answer and lift the freeze in one act with "/sdlc:approve <ID> --unfreeze --reason ...", or "sdlc approve <ID> --unfreeze --reason ...". A frozen test that trunk changed too is not refused where it is, byte for byte, the clean merge of the frozen copy and trunk's, made with no merge driver or attribute; a conflict resolved by hand, or any other byte, is. An assistant does not lift the freeze: it hands the story to a person with "sdlc escalate frozen_test_wrong" and stops`)

	ReasonRequired = register("SDLC-E0026",
		`pass --reason with the one line that explains why the tests have to change`)

	UnknownReviewer = register("SDLC-E0027",
		`run "sdlc review list" to see which reviews this gate expects`)

	UnknownVerdict = register("SDLC-E0028",
		`use one of: approve, block, note`)

	ReviewsMissing = register("SDLC-E0029",
		`delegate to the reviewers this gate expects -- "sdlc review list" shows who is outstanding and, for each stale review, the files or the PLAN.md sections that changed since it, which is all a resumed reviewer needs to read again. A rebase that leaves the story's own change line for line the one reviewed keeps the reviews, and so does an edit to PLAN.md's "## Where each finding landed" section alone`)

	ReviewBlocks = register("SDLC-E0030",
		`fix what the reviewer found, then have the same reviewer look again`)

	GateOutOfOrder = register("SDLC-E0031",
		`record the earlier gate first -- "sdlc status" shows where this story stands`)

	TreeNotCommitted = register("SDLC-E0032",
		`commit the work, or stash what does not belong to this story by path with "git stash push -- <path>", then record the gate`)

	RepositoryUnreadable = register("SDLC-E0021",
		`check that git is installed and that this directory is a repository git can read`)

	GateDocumentsMissing = register("SDLC-E0020",
		`store the gate's documents with "sdlc artifact write", then record the gate`)

	ArtifactTooLarge = register("SDLC-E0019",
		`store the document itself and link to the bulk from it — a gate's document is read by a person`)

	UnsafeStoryID = register("SDLC-E0015",
		`rename the story so its id is letters, digits, dots, dashes and underscores -- for example AUTH-3`)

	ConfigInvalid = register("SDLC-E0045",
		`change the settings the message names in .sdlc/config.json — docs/configuration.md says what each one takes; for a newer version, upgrade sdlc`)

	TrunkMoved = register("SDLC-E0046",
		`record the gate as failed, hand the story to a person with "sdlc escalate", and stop; a person keeps the commits or reverts them, and answers with "/sdlc:approve <ID>", or "sdlc approve <ID>", after which "sdlc start" picks the story up from where trunk is then. A HEAD brought forward onto trunk in the story's own worktree, with no commit of the story's own, is not refused: the next gate takes it as the story's base`)

	AcknowledgedUnknown = register("SDLC-E0047",
		`run "/sdlc:ack", or "sdlc ack --through <commit>" in your own terminal to acknowledge a commit git has, or remove .sdlc/state/acknowledged to list every story; meanwhile "sdlc log --since <commit>" starts after a commit you name, and "sdlc log --all" lists every story`)

	SessionElsewhere = register("SDLC-E0048",
		`a person takes the story over by typing /sdlc:next in this Claude Code session, or runs the command in their own terminal, outside Claude Code; an assistant stops and tells the person that the story is being worked on in another session and only they can move it here, and does not run "sdlc start"`)

	// NoteOutsideRange and the two after it quote a command that has quotes of
	// its own in backticks, as a person would paste it: in double quotes, its
	// own were printed with a backslash before each.
	NoteOutsideRange = register("SDLC-E0049",
		"re-run the gate with the sha corrected or dropped: `sdlc gate commit pass --note \"...\"`")

	StoryHeldElsewhere = register("SDLC-E0050",
		"a person runs the command in the checkout that holds the story, named above, or moves the story here with `/sdlc:release <ID> --reason \"...\"`, or `sdlc release <ID> --reason \"...\"` in their own terminal, then `sdlc start <ID>` in this checkout; an assistant stops and tells the person which checkout holds the story, and runs neither \"sdlc start\" nor \"sdlc release\"")

	HoldingCheckoutMissing = register("SDLC-E0051",
		"if that checkout is gone for good, a person runs `/sdlc:release <ID> --reason \"...\"`, or `sdlc release <ID> --reason \"...\"` in their own terminal, after which `sdlc start <ID>` works in any checkout; until then no checkout can record anything for the story; an assistant stops and tells the person, and does not run it")

	NoMainCheckout = register("SDLC-E0052",
		`work in a clone made without --bare, or in the main checkout of a repository made with "git init --separate-git-dir", where the backlog, the story records and the claims on stories can be kept`)

	// WorktreeNotMade is the fix for a cause nothing else describes. Every cause
	// sdlc start knows replaces it with one of its own; this one is fixed text
	// and names no path.
	WorktreeNotMade = register("SDLC-E0053",
		`see the message above for what is in the way, then start again, or set git.worktrees to false in .sdlc/config.json; an assistant stops and tells the person`)

	// BranchBehindTrunk and LandingCheckFailed are the general fixes: the landing
	// gives each state it refuses a fix of its own, and these are for a reader
	// who arrives from the code alone.
	BranchBehindTrunk = register("SDLC-E0054",
		`"sdlc stop" puts a story onto a trunk that only moved on by itself, so this is a state it does not: where trunk was rewritten or went back, or story/<ID> holds a merge, a person rebases story/<ID> onto trunk in the story's worktree, .sdlc/worktrees/<ID> in the main checkout, as the message above says, then runs "sdlc stop" there again, which runs the configured commands on the rebased tree, and an assistant hands the story to a person with "sdlc escalate" and stops; where trunk moved while the landing ran, run "sdlc stop" there again: an assistant does so up to three times and, where the third is refused too, hands the story to a person with "sdlc escalate" and stops`)

	LandingCheckFailed = register("SDLC-E0055",
		"read what the message above says the check or the configured commands found. Where a configured command failed, the story stays with its session: run the command in a checkout that has trunk checked out with nothing uncommitted, which the main checkout usually is, and where it passes there, record `sdlc gate implementation fail --story <ID> --note \"...\"` in .sdlc/worktrees/<ID>, rework the story through its gates and run \"sdlc stop\" there again; where it fails there too the failure is trunk's own, and \"sdlc stop\" lands the story once a person has put trunk right. Any other check is a person's to put right: they do what the message says and run \"sdlc stop\" in .sdlc/worktrees/<ID> again, or reopen the story: answer the escalation first with \"/sdlc:approve <ID>\", or \"sdlc approve <ID>\" or its --reject in .sdlc/worktrees/<ID>, then run `sdlc gate implementation fail --story <ID> --note \"...\"` there, then /sdlc:next; \"sdlc stop\" run by a person runs the story's code and the repository's git settings with that person's own privileges, so read the story's changes first; for those checks an assistant hands the story to a person with \"sdlc escalate\" and stops")

	UncommittedOnTrunk = register("SDLC-E0056",
		`in the checkout named above, stash the changes it names, or commit them (a commit moves trunk, so the next stop puts the story onto it before it lands), then run "sdlc stop" in the story's worktree again; they are a person's changes, so an assistant hands the story to a person with "sdlc escalate" and stops`)

	StaffingOff = register("SDLC-E0067",
		`the project manager is disabled in team.agents.project-manager.enabled, so there is no staffing to record or change; every enabled agent takes part and each runs as its definition says. To use the staffing, a person deletes that setting or sets it to true in .sdlc/config.json (docs/configuration.md says how)`)

	StaffingNone = register("SDLC-E0068",
		`no staffing is recorded for the story: delegate to sdlc:project-manager, which records one with "sdlc staffing set"; until it has, every enabled agent is needed`)

	StaffingInvalid = register("SDLC-E0069",
		`a staffing names each enabled agent and each of its instances once, with a reason, and for each one it needs a model, an effort and a reason for them; one that is recorded is changed with "sdlc staffing amend <agent> --reason ..."`)

	StaffingNeverLeftOut = register("SDLC-E0070",
		`keep the agent: the agents that do a gate's work, the verifier, the code reviewer, and security on a story recorded as security-sensitive always take part; ask for a lower model or effort instead of leaving it out`)

	StaffingOutsideLimits = register("SDLC-E0071",
		`ask for a model from "team.models" and an effort from "team.efforts", neither below what the agent's "lowest" in team.agents has; a person changes those lists in the project's configuration`)

	StaffingAssigned = register("SDLC-E0072",
		`a person chose this for the agent, so it stays as it is: leave it out of the change; only a person changes it, with "/sdlc:assign", or "sdlc staffing assign" in their own terminal`)

	StaffingReviewBlocks = register("SDLC-E0073",
		`the reviewer's latest review is a block, and leaving it out would pass the gate over it: take its findings through rework and have it review again, then amend once its latest review is no longer a block; where the block itself is wrong, hand the story to a person with "sdlc escalate <type> --message ...", who answers the reviewer or records the gate as failed`)

	StaffingAssignInSession = register("SDLC-E0074",
		`"/sdlc:assign", or "sdlc staffing assign", is a person's: a person types the first in Claude Code, or runs the second in their own terminal, outside Claude Code; an assistant stops here and says what it would have asked for`)

	StoryConflictsWithTrunk = register("SDLC-E0075",
		`a person, in their own terminal, in the story's worktree, .sdlc/worktrees/<ID> in the main checkout: "git rebase <trunk>"; they resolve the files it stops on, "git add" them and carry the rebase on as git says until it finishes; then "sdlc stop" there, which runs the configured commands on the result. Where an assistant handed the story over, "/sdlc:approve <ID>", or "sdlc approve <ID>", comes before that stop and after the resolving, so that the approval is of the work as it now is; where the story waits for a person, by its tier or a path its change touches, the rebased work is approved again, and where no question is open that stop says so with SDLC-E0037. That rebase is git's own and not sdlc's: it runs the hooks, merge drivers, editor and filters the repository's configuration names, with that person's privileges, so read "git config --show-origin --list" and .gitattributes there first. An assistant does not resolve the conflict: it hands the story to a person with "sdlc escalate" and stops`)

	MapChangeNotOnTrunk = register("SDLC-E0076",
		`the story has landed and stays landed; only its change to CODEMAP.md is waiting, kept in the repository's git directory. A person, in the main checkout, puts right what is named above and then uses "/sdlc:remap <ID>", or "sdlc remap <ID>", typing the first in Claude Code or running the second in their own terminal; either makes the change where it still applies, "/sdlc:remap <ID> --replace", or "sdlc remap <ID> --replace", puts the kept sections over what trunk's map holds under their headings, and "/sdlc:remap <ID> --drop", or "sdlc remap <ID> --drop", discards the kept change. An assistant says so and runs none of them`)

	NoMapChangeToRepair = register("SDLC-E0077",
		`there is nothing to do for that story: "sdlc status" names each landed story whose change to CODEMAP.md is still waiting, and the command a person runs for it`)

	MapSectionsRefused = register("SDLC-E0078",
		`send the whole set again on standard input, from a Bash heredoc so that every line ends with a line feed alone, its delimiter quoted so that the shell runs nothing in the text: each section is a line that is exactly "<!-- sdlc:add -->" or "<!-- sdlc:replace -->", then its heading as two hash marks, a space and the text, then at least one line under it, with no heading at that level or above, no fenced block left open and no conflict marker; storing again replaces what was stored`)

	// PersonsCommandInClaudeCode has the general fix, which `sdlc help` and
	// the docs read; the CLI gives each command a fix of its own, with its
	// slash command and the story it names.
	PersonsCommandInClaudeCode = register("SDLC-E0079",
		`a person types the command's slash command in Claude Code with the same arguments, "/sdlc:approve" for "sdlc approve" and likewise "/sdlc:unfreeze", "/sdlc:ack", "/sdlc:remap", "/sdlc:release", "/sdlc:promote" for "sdlc promote", and "/sdlc:assign" for "sdlc staffing assign", or, in Claude Desktop, types "!" and the command with the same arguments at the prompt, as "!sdlc approve US-001", or runs the command in a terminal outside Claude Code, in a window they opened themselves; an assistant stops here and says what it would have run, and tries no other way of running it`)

	ConflictMarkersAdded = register("SDLC-E0080",
		`a person puts each file the message names right: they resolve the unresolved conflict in it, or take out the lines that are not one, commit, and run the commit gate or "sdlc stop" again; where the lines are meant to be there, a person lists the file in "paths.conflict_markers_intended" in .sdlc/config.json, in a commit to the trunk branch, because "sdlc stop" reads trunk's copy and not the story's, and then runs "sdlc stop" in the story's worktree again. An assistant hands the story to a person with "sdlc escalate" and stops: it does not resolve the conflict and does not edit that list`)

	// TooManyLinks and LinkBudgetSpent are the hook's refusals at a bound on
	// the symbolic links it follows to place a command's words. Their reasons
	// carry the figures, from internal/pathrules; the fixes leave them out, so
	// that the two cannot drift apart.
	TooManyLinks = register("SDLC-E0081",
		`name the place the word leads to directly, without the links. To find it, follow the links one at a time: "readlink <link>" (macOS, Linux) or "(Get-Item <link>).Target" (PowerShell) prints where one link leads; "realpath" and other tools that resolve the whole path in one go stop at the system's own limit and fail on these words. From a working directory reached through that many links, "cd" to a directory with a shorter path, one that names the place without the links, then run the command again. If a chain of links that long is not one you made, find out who made it before writing through it; if you are an assistant, ask the person where it leads, or to run the command`)

	LinkBudgetSpent = register("SDLC-E0082",
		`split the command into several, each naming fewer paths that go through symbolic links, or name each place directly, without the links; the budget is a count of the links followed for one command, across all its words, not a time`)

	// PathTooLong is the hook's refusal of a path longer than the system looks
	// up in one go, where it cannot follow the links on the way as it does for
	// TooManyLinks.
	PathTooLong = register("SDLC-E0083",
		`make the full path shorter, from the root of the disk, by moving or renaming the directories on the way to it, and name it again; running the command from a directory nearer the file does not help, because the hook reads the full path whichever way it is named. From a working directory whose own path is that long, "cd" to a directory with a shorter path, then run the command again. If you are an assistant, ask the person to run it`)

	// PlanRevisionNotKept is a reviewer's diff that cannot be given: the plan its
	// review was stamped with is not there to diff from, or is no longer what its
	// name says. A diff from anything else could hide a change from the reviewer.
	PlanRevisionNotKept = register("SDLC-E0084",
		`give this reviewer the whole plan this round: start it afresh with the path to PLAN.md. Nothing else needs doing, and its verdict counts the same`)

	// FreezeCheckRefused is every refusal of `sdlc freeze` that commands.freeze_check
	// or the narrow run of the new tests makes: the check failed, changed a test
	// file, ran inside itself or could not be run, a name could not be handed to
	// it, the freeze moved while it ran, or the narrow run passed where no
	// person's late unfreeze lets it, or could not run. The CLI gives each
	// state a fix of its own; this is the general one.
	FreezeCheckRefused = register("SDLC-E0085",
		`read what the message above says commands.freeze_check found. Nothing was frozen. Where the check failed or changed a test file, the test author corrects the files it names and runs "sdlc freeze" again, and nobody needs a person for this; a name with a line break in it is renamed first. Anything no correction to a test file can clear is a person's: a shell that is not on PATH, a program the check needs that is missing, a check that fails whatever the tests hold, one that rewrites a test file every run, or one that runs "sdlc freeze" itself. The person puts commands.freeze_check right in the configuration, and "sdlc freeze" is then run again. Where commands.test_files, the run of the new and changed tests, passed, the test author makes each new test fail for the reason it is there and runs "sdlc freeze" again; only after a person's unfreeze, once the story's implementation gate is recorded, is a passing run frozen, since rows added after the code cannot be seen to fail`)

	// BlockWithoutImportant is a block recorded with no important finding counted.
	// A block costs a whole round, and a review with only nits does not earn one.
	BlockWithoutImportant = register("SDLC-E0086",
		`pass --important with the number of important findings the review names; a review with only nits is an approve, with --nits and the nits listed`)

	// OldSettingReplaced is a configuration that still holds a setting the team
	// section replaced. A file that loaded with the old key ignored would run a
	// project with its agents configured otherwise than its person wrote them.
	OldSettingReplaced = register("SDLC-E0087",
		`move each setting the message names to its key in the team section of .sdlc/config.json, as the message says, and delete the old one; docs/configuration.md#upgrading-from-the-staffing-section has the table. For a story in flight, that section gives the route: edit the file on trunk, since editing the file in the story's worktree only moves the refusal to the landing`)

	// TeamUnusable is a team section that names an agent that does not exist, or
	// holds a value the loop cannot use. Every problem in the file is listed at once.
	TeamUnusable = register("SDLC-E0088",
		`correct each problem the message lists in the team section of .sdlc/config.json; docs/configuration.md#team says what each setting takes`)

	// FindingsDisagree is a review whose --finding flags do not list what its
	// counts say, or that counts findings at the design or code review and lists
	// none: a finding nobody listed is one nobody can close.
	FindingsDisagree = register("SDLC-E0089",
		`list each finding the review counts with --finding "<important|nit> [path]: <text>", one flag for each: as many important ones as --important says, and no more nits than --nits; or give --important and --nits the numbers the review lists. Nothing was recorded, so run the command again`)

	// ClosingWithoutReason is --declined or --referred with no reason: the reason
	// is what the raising reviewer and the verifier judge.
	ClosingWithoutReason = register("SDLC-E0090",
		`give the reason, in one line, with --reason "<why>"; or fix the finding and close it with --fixed`)

	// ReferredInTheStory is --referred of a finding about a path the story changes.
	ReferredInTheStory = register("SDLC-E0091",
		`fix it and close it with --fixed, or close it with --declined --reason "<why>": a defect in a file the story changes is fixed in the story or declined, and --referred is for something outside the story's files that cannot wait. Where a gate refused, close each finding it names again in one of those two ways, then pass the gate again`)

	// FindingsOpen is a gate that waits for the findings before it to be closed:
	// verification for the design review's, the commit for both reviews'.
	FindingsOpen = register("SDLC-E0092",
		`close each finding the message names with "sdlc finding close <gate> <role> <F-n>" and one of --fixed, --declined --reason "<why>" or --referred --reason "<why>", fixing it first where it is to be fixed; then pass the gate again`)

	// FindingsDropped is a gate reading a record that holds fewer findings than
	// its reviews listed: an sdlc that predates the findings saved the record
	// and dropped them, and read as none they would let the gate pass.
	FindingsDropped = register("SDLC-E0093",
		`have each reviewer the message names record its review again with "sdlc review add" and one --finding for each finding it listed, whose text is in its review documents under .sdlc/stories/<ID>/reviews/, then close them with "sdlc finding close"; and run this sdlc, or a later one, everywhere the record is saved: "sdlc version" gives the one on PATH, and the plugin's is the sdlc in the plugin's bin directory`)

	// DecisionRefused is an `sdlc decide` that is missing a part, holds one the
	// record cannot take, or names a story whose decisions nobody would read.
	// Each refusal sets its own fix, naming only what it refuses; this is the
	// general one.
	DecisionRefused = register("SDLC-E0094",
		`give each part of the decision on one line each: --question "<what was decided>", --option "<an option>" at least twice with no two the same, --chosen with one of the options word for word, --reason "<why>", and --by with the agent whose recommendation or ruling was applied. Nothing was recorded, so run the command again`)
	// GateRunRefused is "sdlc gate implementation pass" refused by the commands
	// it ran: one failed, missed its threshold or printed no coverage figure,
	// could not be started, wrote a file of the tree it ran on, or the story
	// changed under it. The landing keeps SDLC-E0055 for its own run.
	GateRunRefused = register("SDLC-E0095",
		`read the file under .sdlc/stories/<ID>/ that the message names: it holds everything the commands printed. Where a command failed, the implementer puts the work right in the story's worktree and "sdlc gate implementation pass" is recorded again, which runs the commands again; each such refusal counts as a fail of the gate towards loop.max_rework_rounds. Where a command could not be started, wrote a file of the tree it ran on, or the story changed while it ran, or where SDLC_RUN_DIR was already set, nothing was recorded: a person puts the program, the shell or commands.<key> in .sdlc/config.json right, a command is made to write only under SDLC_RUN_DIR or a path git ignores, or SDLC_RUN_DIR is unset, and the gate is recorded again; the same refusal twice goes to a person with "sdlc escalate"`)
	// PromoteRefused is "sdlc promote" refused for what it was asked to do: a
	// story that is not done, a maturity not above the one the story was done at,
	// or a word that is not a maturity (US-070 AC-11). A model's session is
	// refused before this, with SDLC-E0079.
	PromoteRefused = register("SDLC-E0096",
		`promote raises a story that is done, in the backlog and with every gate of its record passed, to a maturity above the one it was done at, poc below mvp below production; the reason above says which of those it is not. Where it is the story, finish it first, or run promote in the checkout where it was worked; where it is the maturity, name one of poc, mvp and production above the story's own, as a person does with "/sdlc:promote <ID> <maturity>", or "sdlc promote <ID> <maturity>", the first typed in Claude Code and the second run in their own terminal. No command lowers a maturity, and a story done at production has nowhere left to go`)

	// RefreezeRefused is every refusal of "sdlc refreeze", the freeze lifted
	// included (US-132 D-7). Each refusal sets a fix of its own, saying who
	// clears the condition it names; this is the general one.
	RefreezeRefused = register("SDLC-E0097",
		`"sdlc refreeze" takes a test author's correction of the frozen tests only where (a) the acceptance criteria are as they were frozen, (b) the run of the changed and new test files fails at the commit the story was cut from, (c) every frozen test is still there by name, (d) every staffed test reviewer approves the tests as they are, and (e) the story has a correction left under freeze.max_corrections; the message names each that failed. Nothing was written. Each refusal's own fix says who clears what it names: where a correction clears it, the test author corrects what the message names, the test reviewer looks again, and "sdlc refreeze" is run once more; where a correction cannot clear it, or the same refusal comes twice, it goes to a person with sdlc escalate frozen_test_wrong --message "<each test, its criterion, the condition refused>", and only a person lifts the freeze, with "/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal`)

	// LandingInterrupted is a landing ended by a signal to sdlc itself, not by a
	// command that failed: SDLC-E0055 told a session to rework a story whose stop
	// had only been interrupted, and a code never takes a second meaning
	// (US-157 AC-3).
	LandingInterrupted = register("SDLC-E0098",
		`run "sdlc stop" in .sdlc/worktrees/<ID> again: a configured command that passed on the same tree is not run again. The stop was interrupted while it ran the configured commands, so nothing failed and nothing landed. An assistant counts this among its three stops, and once the third has not landed, hands the story to a person with "sdlc escalate" and stops`)

	// StaffingStepSkipped is a re-staffing that skips a step of the order
	// (US-141 AC-3). The fix each refusal sets names the one step it would
	// take; this one is for a reader who arrives from the code alone.
	StaffingStepSkipped = register("SDLC-E0099",
		`an amendment raises an agent one step of the order at a time: its effort one step up "team.efforts", no higher than "team.effort_ceiling"; at the ceiling, its model one step up "team.models", with its effort one lower where the agent's "lowest" allows; never both at once. A check, a lowering and leaving an agent out are not limited, and an agent brought back is judged against what it last had. Amend again with the one step the message names; where no raise is left, a person raises the agent with "/sdlc:assign", or "sdlc staffing assign" in their own terminal`)

	// RunNotRecorded is a verification pass whose VERIFICATION.md has no
	// "## Run" section naming one of the story's criteria, where the project
	// sets commands.run (US-137 AC-2). Before it, every gate could pass on
	// tests alone, and a program that never ran for real was called done.
	RunNotRecorded = register("SDLC-E0100",
		`have the verifier run commands.run in the story's worktree and record under "## Run" in VERIFICATION.md the command, its exit status and what it showed for each criterion it exercised, naming the criterion by its id; the verifier stores the document with "sdlc artifact write verification", then pass the gate again`)

	// SandboxRequired is a subagent's own repository refused: git init,
	// clone, worktree add or a submodule spelling (US-127 AC-5). Each one an
	// agent made per role and round left a git fsmonitor daemon running, and
	// hundreds of them filled the machine's memory.
	SandboxRequired = register("SDLC-E0101",
		`run "sdlc sandbox --agent <your role>" once from the story's worktree and work in the directory it prints, with git as it stands there; make no repository of your own`)
)

// entry is one row of the catalogue.
type entry struct {
	code Code
	fix  string
}

// catalogue holds every registered code in registration order.
var catalogue []entry

// byID guards against two conditions sharing a code, at init time rather than
// at test time, so a duplicate cannot reach a build that skipped the tests.
var byID = map[string]int{}

func register(id, fix string) Code {
	if _, dup := byID[id]; dup {
		panic(fmt.Sprintf("sdlcerr: %s is registered twice — codes are API and are never reused", id))
	}
	if fix == "" {
		panic(fmt.Sprintf("sdlcerr: %s has no fix — an error without a fix is not finished", id))
	}
	byID[id] = len(catalogue)
	catalogue = append(catalogue, entry{code: Code{id: id}, fix: fix})
	return Code{id: id}
}

func fixFor(c Code) string {
	i, ok := byID[c.id]
	if !ok {
		// Unreachable: Code cannot be constructed outside this package.
		return `this is a bug — please open an issue at https://github.com/bbsnly/sdlc/issues`
	}
	return catalogue[i].fix
}

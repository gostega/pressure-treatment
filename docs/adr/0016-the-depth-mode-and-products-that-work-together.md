# ADR 0016 — The depth mode, and products that work together

Status: accepted, 2026-12-24. James: *"this is sort of a new mode … Not
strictly 'can a new user get up and running' but more than that, going into
detail of using it, and checking the app against all the personas, scenarios,
gotchas, features, design intent, historical notes, etc and integration
realworld fieldtesting as well."* The shape below is the session's call and
provisional until he has read the first two runs.

## Context

Every run so far asks one question: can a stranger set this up from its
README? The adopter starts with nothing and stops when it works. That says
little about a product whose value comes after a month of use, and nothing
about two products that are meant to work together, where the hard part is the
day the second one arrives and the first is already full.

It also leaves most of what is known about a product unused. Its own registers
say who it is for, what must stay true, which moments of change matter and
what it refuses to be. Nothing compares a run with them.

## Decision

**Two roles, kept apart.**

1. *The adopter stays blind.* Same rules as before: documentation only, no
   source, no registers. It gets a full machine instead of an empty one, more
   to do, and a longer budget. What it does is the evidence.
2. *The assessor is informed.* After the run, the operator's session reads the
   target's registers and goes through them entry by entry against that
   evidence: **held**, **broken**, or **not exercised**. An entry nobody
   exercised is said to be so; it is not a pass. A finding must point at the
   transcript, a screenshot or the probe, and is checked against the source
   before it is filed.

The adopter must not become the assessor. Someone who has read the invariants
looks for them, and stops behaving like Wren.

The registers are the maintainer's notes, so the assessment is written there
and not here (ADR 0013). One row per entry: register, entry, verdict,
evidence, and the finding's id if there is one.

**A machine with a past.** A target's `vm:` block may name `prepare: <dir>`.
Its `run` goes to the box after the workspace, runs as root with the company's
id, and is removed before the adopter starts. For `ubervent-itapp` it installs
whichever product the company already uses and fills it through that product's
own API, from `vm/prepare/estates/<company>.json`.

**Several products in one test.** `also:` lists the others. Each is given on
the command line as `--also id=repo@commit` and its commit is in the record.
`keep:` reduces a checkout to its documentation, and `also:` requires it: the
source rule names one directory or extension and would not watch a second
product. `build:` makes the program at the staged commit in a clean worktree,
for a version that has no release.

**A browser.** Products used through a screen are tested through it. The box
has Debian's Chromium and Playwright's command-line client, and the persona
says how to drive them. The home persona may not write programs or call an
API; if that is the only way, the product cannot do it.

**The first target** is Ubervent and ITApp, joined both ways: a household
whose house is in Ubervent and wants ITApp (`pellbrook-house`), and a firm
whose register is in ITApp and wants Ubervent (`thornquay-instruments`). One
checker serves both. It compares the two databases with the estate and does
not care how the join was made; the transcript says that.

## Known before the first run

There is no join to test on Ubervent's side. ITApp issues a pairing QR and
accepts a scan journal; at these commits nothing in Ubervent redeems the one
or sends the other, and its spec records connected mode as "v2, recorded
intent only". So the first runs are a baseline: what each person tries, what
they fall back to, and what the join would have to do for them. They are not
evidence against either product for lacking a feature its spec defers. They
may be evidence about what its documentation leads people to expect.

## Rejected

- *One informed tester.* Cheaper, and it would find what it was told to look
  for. The setup mode's findings came from people who did not know.
- *Scoring the assessment.* Registers differ in size and most entries are not
  exercised by any one run. A percentage would reward short registers.
- *Waiting until the join is built.* Watching people try without it is the
  cheapest design input it will get.

## Consequences

- Personas differ from the setup mode's in more than one way, so a depth run
  is not comparable with a setup run of the same product.
- Persona and direction change together between the first two runs. A
  difference between them cannot be put down to one or the other; the crossed
  pair (a firm that starts from Ubervent, a home that starts from ITApp) would
  say.
- The assessor's first job is to disbelieve the adopter. An adopter drives the
  browser from a shell and may filter what it prints, so "nothing happened"
  needs a screenshot behind it. A thing the machine was given in an odd state
  is the runner's fault, not the product's.
- Two sides that agree prove little when one person typed both. The checker
  compares each with the documents, not only with the other.
- A model is not troubled by what troubles a person. In the first two runs
  neither adopter remarked on a confirmation that named its things only by
  code; the assessor saw it in a screenshot. James: *"make sure the testers
  report things that a human would find troublesome."* The prompt, for every
  target and both modes, now asks for a friction list, and the assessor still
  looks at the pictures with that question in mind.
- No camera, so scanning is only tested as far as a typed code goes.

## Amendment 1, 2026-12-25: firms with a service desk, and what a loan means

**Three more people for `ubervent-itapp`, each with a desk of their own.**
James: *"make sure you have a persona, or two, that uses their own
ticketing/servicedesk. One must use Spiceworks as that's very common under
small IT shops/single admins"*, then Freshdesk, and Jira as *"the bigger
company goto, and I'd like to be able to break into that market"*.

| Persona | Company | Desk | What is different about them |
|---|---|---|---|
| `spiceworks-admin-week` | `hollinwick-joinery` | Spiceworks | alone, interrupted, writes no scripts; its list is in AssetTiger and both programs start empty |
| `freshdesk-lead-week` | `averstoke-lettings` | Freshdesk | a team of three who must keep to it; tenants' details in the tickets |
| `jira-service-manager-week` | `brackenmoor-freight` | Jira Service Management | cannot change Jira; must show which request approved a change; decides for six more sites |

ITApp keeps no tickets, by its own scope: the desk stays where people ask, and
the register says what is true of the thing. These runs try that where a desk
is already in use. The Freshdesk and Jira firms have the same job as
`thornquay-instruments`, and the week's changes come from closed tickets instead
of a walk. Some tickets
change nothing in the register, one is a loan, and one brings something new.

- *The Spiceworks firm is deciding whether to move.* James asked
  for this one to be weighing up a move off its asset tracker. So nothing is
  prepared on its machine (`first: null` in the estate): it has an
  export, the stickers' old numbers and a list of what the old tool did for it,
  and must recommend moving or staying. The checker wants places and things in
  both programs, and says how many of the old numbers each still holds.
  AssetTiger's price and features are from its own site on 2026-12-25; the
  export's column names are a likely set, not a confirmed one.
- *The desk is not there.* All three are other people's hosted services, and a
  tester gets no account on one. It has the week's closed tickets, copied out
  as a person would. No vendor's export is imitated: their real column names
  could not be confirmed. So nothing here tests an import from a desk or an
  integration with one.
- *Whether a ticket and a thing can find each other* is asked for in the
  requests and has no stage. The assessor judges it from the transcript and
  the register.
- They differ from each other and from `it-admin-week` in more than one way,
  so a difference between two of them is not down to the desk alone.

**A lent thing keeps its place in ITApp and says who has it.** James decided
this on gostega/itapp#23. The checker used to want the thing moved to the
borrower in both programs. An estate now lists `lent:` apart from `after:`:
in Ubervent the thing is with the person, in ITApp it is still where it
belongs and names the borrower in a field, a note or a link. ITApp has no
loaned status yet; when it has, the checker should ask for it. Probes from
before this date did not collect links, so an old run judged again can miss a
borrower who was only linked.

## Amendment 2, 2026-12-25: trying the products on an idea

James asked for a run *"examining litenform and ubervent readiness/gaps as a
solution to one of my ideas"*: a charity shop scans what it is given, is told
when a customer has asked for that book, and the customer is told or put in a
queue for staff to ring. (Litenform is ITApp's new name; the program still says
ITApp.) Neither product claims to do this. Ubervent's spec leaves it out of
version 1.

**A target of its own**, `targets/ubervent-itapp-wants/`, with the same
machine as `ubervent-itapp` and different work and stages. Both programs are
running and empty at the start, because installing them is not the question.
**A stage that is not reached is an answer about the idea, not a fault in a
product.** Findings are filed only where a product falls short of something it
says, or James wants the feature.

**What the screen said is recorded, not reported.** The tester has read the
wants book and cannot help spotting a wanted book itself, which is the one thing
the job must not depend on. So the barcode scanner is a small program on the
box (`vm/prepare/shop`): it types the number into the browser as a real one
does and keeps the page's text before and after. The checker reads that. It
also deals out the books one at a time, so nobody can read ahead, and answers
the telephone.

- *A handheld scanner, not a phone.* The machine has no camera, and Ubervent
  reads only QR codes (its ADR 0007). A shop with a till has a scanner.
- *The books are real,* as the makes of equipment are in other firms: which
  edition has which number is the difficulty. ISBNs were checked against Open
  Library. Two of the eight wanted books have no barcode; of the other six,
  three were asked for by title or author alone and two by an old ten-digit
  number.
- The persona may use the two programs' screens and nothing else.

## Amendment 3, 2026-12-28: a phone with a camera, and a kitchen

James asked for Ubervent's barcode work to be pressure treated while he slept.
It is about a phone held over a tin, and no machine here had a camera.

**A target of its own**, `targets/ubervent-pantry/`: Ubervent alone, with a
house in it and no food, and a fortnight of an ordinary kitchen. It is on the
same machine as the other two, and it is one product, so the parts of this
record about the join do not apply.

**The camera is a file the browser plays.** Chromium can take its camera's
picture from a video file, which it reads over and over. `vm/prepare/hands`
draws the thing being held up into that file while it plays, and takes it away
after a few seconds. Nothing is stubbed in the product: its own scanner finds
the bars in a moving picture. `hands` keeps the page's text before and while
the thing was held, and a screenshot. The prepare step proves that the picture
arrives before anybody sits down.

- *Not evidence of a real phone:* no focus, glare, curve or shaking hand. A
  scuffed barcode is drawn with a third of its bars gone, so it cannot be read
  at any angle.
- *Put down by itself.* A model thinks for longer than anybody holds a tin, and
  a scanner that reads the same tin again meanwhile would be this target's
  fault and not the product's.

**The checker counts by barcode**, because the tester chooses the names. The
groceries and their brands are invented, with numbers starting 950, which no
shop's goods have. The jar of peanut butter has an American form of number and
the cheese a shop's own. The book and its ISBN are real.

**The traps are ordinary ones:** two brands and sizes of one thing beside nine
older tins of no known brand, a carton with a number of its own, two tins of
one maker and size with different contents, and a second copy of a book that is
only passing through.

## Amendment 4, 2026-12-28: many things at once, and a bad signal

Ubervent's camera learned to collect, to teach and to pick one label of several.
The fortnight above asks for none of that. James asked for a second set of jobs.

**A target of its own again**, `targets/ubervent-scanner/`, with its own house,
documents and checker. The machine, the phone and `hands` are the pantry's, by
link, so the first household's run can be repeated with one thing changed. What
is new in `hands` appears only in a house that asks for it, and the pictures and
words the first household gets are the same byte for byte.

- **Up to eight things in one picture**, all inside the middle of it. A phone's
  screen shows less than its camera sees, and an app may read only what it shows.
  The first drawing had its outer columns off the screen.
- **The signal** is the whole phone's. *None* takes the browser offline. *Slow*
  delays the app's port by about a second and a half there and back. The prepare
  step proves that slow is slow and good is not.

**The house starts with a past:** food known by barcode, a list with four things
on it, and one tin taught as the wrong thing.

**Nobody is told what the camera can do now.** The documents give the jobs and
say it does more than it did. Whether the way to do six at once is found is part
of what is being asked.

**The traps:** two cartons whose tins must not be added up in somebody's head,
things ticked off in the shop and then unpacked by scanning, which can count
them twice, seven labels in view of which one stays, and second copies of a book
of which only one has a label.

## Amendment 5, 2026-12-30: a house that doesn't stand still

Ubervent gained a stocktake, a number to keep, asking the house for something,
a day to be back by, and writing a move down late. No household above meets any
of them.

**A target of its own again**, `targets/ubervent-stocktake/`, with company
`dunmarrow-stocktake`. The persona is the scanner weekend's, and the machine,
the phone and `hands` are the pantry's, by link. The probe now also reads the
journal, what is wanted and the counts that were saved. It only adds to what
the earlier checkers read.

**The traps:** lunch comes in the middle of the count, and what was eaten and
bought is said in the app before the count is finished. A minimum is for two
brands together and then one of them is carried away. There are two places called
Shelf 2. Whoever finds the lost thing isn't whoever asked for it.

**The first run** (2026-12-30, 166 calls) reached eight of the nine. It said the
number to keep was in and the app had it on the other shelf, which is what the
checker is for.

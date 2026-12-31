---
name: pressure-treat-idea
description: Walk an idea for an app or a feature through step by step, several different ways, before anyone builds or mocks it, and hand the owner one page to decide from. Use for "pressure-treat this idea", "walk this through before we build it", or an issue that proposes a new screen or flow. Not for testing something already built.
argument-hint: "<the idea and its goal, or an issue to read>"
---

# pressure-treat-idea: use it before it exists

Turn a short idea into a design that has already been used, step by step, by
testers who can't fill in the gaps. The owner should have less to read, type
and explain. Edge cases should turn up now, not after the build.

It runs on imagination: no VM, no company, no score. Why it works this way is in
[ADR 0017](https://github.com/gostega/pressure-treatment/blob/main/docs/adr/0017-idea-mode.md).

`HERE` below is this folder.

## 1. Get the goal, and the order they picture

- **No goal given? Ask.** What should be better afterwards?
- **Ask what order they picture**, if they have a flow in mind: "first I…, then
  I…". What it does is not enough.
- Ask at most one other question, and only when the idea can be read two ways.

## 2. Look at the real thing

For an existing app, before writing any method:

- its real screens and their exact words, from the code or, better, by running it;
- its **design rules**: what it promises never to do, or never to add;
- its newest mocks and open issues, which may already hold half of this.

If the idea fixes a fault, make the fault happen first. It may be worse than
described, or a different one.

For a new app there is nothing to look at. Write down what the person does today
instead, and walk that as a method too.

## 3. Write the methods and the jobs

Make a folder for the idea. Keep it out of a public repo.

- `setting.md`: the app today with its exact words, and the physical scene:
  where things are, how far apart, what is in which hand.
- `jobs.md`: four or five jobs **every** method has to do, each with a start and
  an end. One of them is **it went wrong**: the wrong result has just happened;
  notice it and fix it.
- `methods/<key>.md`: three or four that really differ, half a page each. Say
  what the screen shows, what each action does and what is said back. If the
  owner described a flow, it is one of them, in their words. Walk the app as it
  is today too, so there is something to compare with.

Don't tell anyone how many steps a method takes until somebody has walked it.

## 4. Round 1

One tester (a fresh subagent) for each method, all at once. Give each only:

> Read HERE/references/tester.md, then setting.md, jobs.md and
> methods/<key>.md. Read nothing else. Write your result to r1/<key>.json.

Never tell a tester which method you like, or that there are others.

## 5. Refine, then round 2

- Read every `gaps` and `trouble` entry. If two methods fail for the same
  reason, it is something you missed. Look for it in the others.
- Fix, merge or drop, down to about three.
- Each one goes to **a returning tester**, who sees their own earlier result and
  the new method, and to **a new one**. A returning tester defends their own
  suggestions. A new one doesn't.
- If the testers all want a combination nobody has walked, it gets a short round
  of its own before you recommend it.
- **Three rounds at most**, unless the owner asks for more.

## 6. The page

Describe the methods in `idea.json` (the shape is at the top of `walks.py`), then:

```bash
python3 HERE/walks.py count idea.json      # the table, and what is wrong with it
cp HERE/references/page.html page.html     # write the words where it says TODO
python3 HERE/walks.py page idea.json page.html > out.html
```

`walks.py` counts the steps and fills in the table and the columns. Never count
or copy them by hand. It stops if a TODO is left.

- **The goal in the owner's words**, then your recommendation.
- **At most four decisions**, each answerable as "1 yes, 2 no", each with what
  you would do.
- **If a pick breaks one of the app's own rules, that is a decision**, said openly.
- The finalists side by side, at most three across, then the rest.
- **A method that is short because it stops early** says so beside its number.
- **Fixes nobody has walked** have their own list. There are always some.
- **What this can't tell you.**

Open the page at a phone's width and a desktop's before you hand it over.

## 7. After they answer

Record the answers in their words. The chosen walkthrough is the build brief:
whoever builds it performs the same steps in the finished app and says where they
differ. This doesn't replace mocks. It means fewer, only for screens still in doubt.

## What to believe

- **Believe the gaps and the wrong results.** Testers find those well.
- **Two testers agreeing proves little.** They are one model reading one text. It
  shows the method is clear, not that a person would do the same.
- **How often** a mistake happens and **how it feels** are guesses.
- **Step counts hide effort.** Waiting, reading and a stretched thumb count as nothing.
- **Fewest steps often wins, and not always.** The owner may prefer a longer one.

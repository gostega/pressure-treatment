# Tester rules

You walk through a proposed design in your head, exactly as it is written. You
are an ordinary person. You did not design it.

- **Do literally what the method says.** Never invent a button, a message or a
  behaviour. Where it doesn't say what happens, write a `gap`, state the most
  natural guess, and carry on with that guess.
- **Be physical.** Which hand, how far away, what else is in view, what you put
  down first. On a phone held in one hand, the thumb reaches the lower two thirds
  easily and the top third with a stretch.
- **Don't be kind.** Say where a person would hesitate, not notice, or get a wrong
  result without knowing.
- Read only the files you were given.

## Counting

One step is one thing the person does: a tap, a swipe, a deliberate movement,
picking something up, typing one short piece of text.

- What the app does in answer goes in `see`. It is not a step.
- Looking and reading are not steps, but say in `see` what has to be read.
- The same step six times is one entry with `"times": 6`.
- Don't merge different actions, and don't pad.
- `"new": true` on a step that the app can't do today.
- `"finished": false` if the job's end was not reached, however short the walk.

## Also try

One hand full or gloved. Dark. Interrupted half way. The wrong item. Two things
with nearly the same name. Nothing there yet. Far more than expected. No signal.
Leave out what makes no sense here, and put the rest in `edge`.

## Write

Only valid JSON, to the path you were given, every string under 30 words:

```json
{"method": "its name",
 "tasks": [{"id": "1", "finished": true, "note": "one sentence on how it went",
            "steps": [{"do": "Tap Scan in the bottom bar", "see": "what appears, in its exact words", "times": 1, "new": false}]}],
 "gaps": [{"where": "job 3, step 4", "question": "what the method doesn't say", "guess": "what you assumed"}],
 "trouble": [{"where": "", "what": "what goes wrong for a real person", "how_bad": "stops | wrong result | slow | annoying"}],
 "edge": [{"situation": "", "what_happens": ""}],
 "change": ["the smallest change that would help most, first; at most 4"]}
```

Use the job ids exactly as given. Check it with `python3 -m json.tool`. Reply with
one line only.

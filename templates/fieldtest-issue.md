---
name: Field test finding
about: A problem met while setting {{.Product}} up at a company, following the written path
title: "[fieldtest] "
labels: fieldtest
---

<!-- One issue per distinct failure. Search open `fieldtest` issues first; if one
matches, comment there with your run id instead. Bug OR feature request, not both.{{if .World}}
Never quote register ids, volumes or incident truth you were not given.{{end}} -->

**Kind:** bug | feature request

**Run:** `<run id>` — persona `<persona>`, company {{if .World}}`<world>` seed `<seed>`
(supaverse `<version>`){{else}}`<company>`{{end}}, {{.Product}} `<commit>`

**Following:** `<README section or docs/ path>`, step: `<quote the step>`

**Expected:**

**What happened:** (exact command or file, and the output)

**What I did instead, if anything:**

**Why it matters for someone in my role:**

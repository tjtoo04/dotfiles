---
name: stealthwriter
description: "Rewrite text so it stops reading as machine-generated, and audit text that has been flagged. Two passes, in the order detectors weight them: predictability in context (formulaic frames, nominalisation, over-selected vocabulary) and the surface tells that detectors and readers both see (not-X-but-Y, forced triads, one-line closers, gloss clauses, dashes, chatbot residue, bold labels). Use when text is flagged by a detector, reads flat or templated, or needs a humanise, paraphrase, detect or surface pass."
---

# Stealthwriter

Detectors do not read meaning. They score statistics, and the statistics that
matter are not the ones the marketing talks about.

**The useful correction.** Public discussion of AI detection is dominated by
"perplexity and burstiness", which is GPTZero's framing. The strongest open
detectors do not measure sentence-length variance at all:

- **Fast-DetectGPT** (Bao et al., ICLR 2024) scores *conditional probability
  curvature* — how much each sampled word sits below the peak of the model's own
  distribution for that context.
- **Binoculars** (Hans et al., ICML 2024) scores the ratio of perplexity to
  cross-perplexity between two models.
- **Stylometry** reaches the same texts from the other side: function-word
  unigrams, POS bigrams and phrase patterns separate human from machine output
  reliably, and LLM POS distributions are described in the literature as
  "strongly frequency-standardised". GPT-4 over-selects a small set of content
  words (`significant`, `notable`, `despite`) well above human base rates.

All three point at the same thing: **predictable word choice in context**. A
uniform sentence-length distribution is a symptom of that, not the cause. Fix
only the rhythm and you have moved a symptom. An earlier version of this skill
optimised burstiness and produced text that still read machine-made, because a
paragraph of evenly-predictable sentences stays evenly predictable no matter how
you chop it up.

So the order of work is: kill the predictable constructions, then change what
the prose does, then clear the surface, then adjust the rhythm.

DIPPER (Krishna et al., NeurIPS 2023) is the evidence that discourse-level
rewriting works at all: it dropped DetectGPT accuracy from 70.3% to 4.6% at a 1%
false-positive rate while preserving meaning. Cheng et al. (2025) found
detector-guided paraphrase beats plain paraphrase, and that plain paraphrase can
make detection *easier*. RAID (Dugan et al., ACL 2024) found the feature-based
detectors are the fragile ones and neural detectors hold up better.

## What the humanizer industry does

Commercial humanizers sell a pipeline. The pipeline is worth stealing even
where the metric is not.

HumanizerAI's public API (`/v1/detect`, `/v1/humanize`) is representative of the
category. It scores text on perplexity, burstiness, readability, simplicity, an
n-gram score and average sentence length. It rewrites at one of three
intensities — `light`, `medium`, `aggressive` — and returns a before/after score
so the user can run the loop again while the number stays high. Their own
documentation says `aggressive` leaves the text "shorter and simpler".

Three things follow, and only one is worth copying wholesale.

1. **The loop shape is right.** Measure, rewrite, measure again, stop at a
   threshold. Stages 3 to 5 below are that loop, with a metric that measures
   something.
2. **The metric is the wrong one.** Perplexity and burstiness are the framing
   the first section argues against. A tool that optimises them is polishing the
   symptom.
3. **The intensity ladder is real, and it costs.** `light`/`medium`/`aggressive`
   maps onto quality/balanced/max here. When aggressive mode shortens and
   simplifies, that is content loss, not style. Budget it.

Independent auditing is less flattering than the sales pages. DAMAGE (Masrour,
Emi and Spero, Pangram Labs, 2025) manually audited 19 humanizers and
paraphrasers and found:

- **Rules-based tools substitute synonyms and nothing else.** Sentence structure
  survives intact, so the conditional probabilities survive with it. This is
  anti-pattern 1 below, measured.
- **LLM-based tools reword whole sentences and paragraphs, and drift from the
  source.** Some add sentences that were never there, and delete ones that were.
- **Most impose a register.** Some write everything at university level, some at
  school level. The good ones adopt the level of the input.
- **The worst insert garbage**: hallucinated citations, stray tokens, `(??????)`,
  fragments of source code.
- **Even the best lose to the original.** On fluency win rate, the top tier beat
  the untouched input 26.0% of the time, the middle tier 14.67%, the bottom tier
  2.67%. Humanizers degrade text. That is the ceiling of the tool-only approach,
  and it is why this skill rewrites rather than swaps.

Borrow the loop, the intensity ladder and the chunking. Discard the synonym
pass, the imposed register and the "99.8% bypass" claims. The transformation
taxonomy and full citations are in `references/humanizer-industry.md`.

## Settings

### Mode

- **humanize** (default) — all six stages. Rewrite plus report.
- **paraphrase** — stages 1, 2 and 6. Restructure without the critique loop, for
  text that was never flagged but reads flat.
- **detect** — stages 1 and 6. Reports signals and a verdict. Never rewrites.
- **surface** — stage 2 only. The humanizer checklist on text that is not
  flagged but reads machine-made.

### Tone

`standard` (default), `formal`, `academic`, `casual`. Tone is the profiler's
`--register`, and only these four are calibrated. Map anything else onto one of
them — professional→formal, technical→standard, narrative→standard — rather than
inventing thresholds. If the user named no tone, infer it and say so.

### Level

- **quality** (`light`) — conservative. Fix the worst signals only. Sentence
  count within ±10%, every technical term and claim preserved verbatim. Use for
  specs, legal, documentation, or text that is nearly fine.
- **balanced** (`medium`) — default. Rewrite at sentence and paragraph level.
  Sentence count may move ±30%; paragraph order may change where the logic
  survives it.
- **max** (`aggressive`) — aggressive. Rework paragraph boundaries and idea
  order, split and merge paragraphs, add a depth layer, delete restatement.
  Facts and claims survive; nothing else is guaranteed.

Level is a budget. A max-level rewrite must still be recognisably the same
document. If the author would not recognise their own argument, you exceeded it.

### Sample

If the user supplies their own writing as a reference, profile it first and
match its numbers instead of the defaults in the table: its sentence-length
stdev, its short-sentence share, its vocabulary level. **The sample overrides
every target in this skill**, including the dash and tricolon rules, because
those are this skill's defaults and not the writer's habits. Match openings,
transitions and punctuation the same way.

## Pipeline

### 1. Analyse

```
python3 ~/.agents/skills/stealth/scripts/profile.py --register academic draft.txt
```

The script scores fourteen checks and reports diagnostics separately. Treat the
numbers as a rubric with a known calibration, not as a detector score: no real
detector reproduces them.

**Calibration matters more than the targets.** Two human-written controls (a
project rules file and a hand-written skill document) score stdev 6.8 and 7.9,
short_share 0.42 and 0.57, ai_lexis 0.0, nominalisation 0.017 and 0.057,
formulaic 0, glosses 0. A uniform machine paragraph of similar length scores
stdev 3.2, short_share 0.0, long_word_share 0.358. **A check that human writing
fails is not measuring machine-likeness — it is measuring formality.** If you
find yourself adding checks, run them against human text first.

`long_share` and `specificity_per100` are printed but not scored, because human
prose misses them. Read them, do not chase them.

Then read for what no counter catches:

- Where does the text take a position? If nowhere, that is the real problem.
- Which sentences exist only to explain the sentence before them? The test is
  blunt: every sentence kept has to give the reader something they did not
  already have, from earlier in the text or from the surrounding conversation.
- Can the reader tell who does what, and what happens when it fails?
- Is the register the author's, or was one imposed? Compare mean sentence
  length and long-word share against the input if there is one.

### 2. Surface pass

The tells that a reader sees at a glance. Most are also counted by stylometric
detectors, because each is a phrase or shape produced whole rather than built for
the occasion. The formatting rows are the exception, and the note under the table
says which is which.

| Tell | Why it is visible | Action |
|---|---|---|
| Chatbot residue: *I hope this helps*, *Certainly*, *Let me know*, *Great question* | Not writing at all; the wrapper around it | Delete. Never rewrite |
| *Not X but Y*, staged candour (*honestly*, *the thing is*), arguing with an absent opponent | The negative half names something nobody claimed | State the claim |
| One-line closer or verdict paragraph (*That is the real win*) | Adds no information; also the standard paragraph cadence | Cut, or replace with a consequence |
| Forced triad, counted enumeration (*four things matter: a, b, c, d*) | The default rhythm, not a decision | Vary, or develop one item |
| Gloss clause (*, which means …*), *-ing* rider (*highlighting*, *showcasing*) | Every claim arrives with its own interpreter | Cut the rider; keep the fact |
| Em and en dashes as the universal connector | A token-level artefact, and a visible one | Replace with the punctuation that states the relation |
| Bold labels, emoji, arrows, Title Case headings, curly quotes | Formatting provenance, not style | Strip. Markdown tells a reader where the text came from |
| Inflated significance (*stands as a testament*, *pivotal moment*) | Over-selected lexis with no fact behind it | Keep the fact, drop the significance |
| Borrowed authority (*experts argue*, *industry reports*, a prestige outlet list) | A name standing in for what was said | Name it and quote it, or cut it |
| *Serves as*, *boasts*, *features*, *represents* | Simple verbs replaced by longer ones | Use *is*, *are*, *has* |
| Repeated sentence openings, stacked qualifiers | Shape signal, weak on its own | Merge, change the subject, or leave it |

Which of these a neural detector sees is not the same for each row. The first
six and the lexis rows carry real signal, because they are formulaic
constructions with almost no conditional information. The formatting rows carry
almost none for a detector that strips markdown, and all of it for a human
reader. Both matter, and the report should say which is which rather than
claiming a detector score for a stripped bold tag.

**Strength.** Act on one sighting: chatbot residue, *not X but Y*, closers,
glosses, and the formulaic frames in stage 3. Need company from another tell in
the same passage: stacked qualifiers, hyphenated pairs after the noun, passive
voice, curly quotes, repeated openings.

**When not to act.** Leave the pattern alone inside a quotation, a title, a
proper name, or a passage that discusses the phrase rather than using it. Text
written before November 2022 is not machine-written. If the user's sample uses
dashes or triads, the sample wins.

### 3. Rewrite

Seven moves. The first three are the ones detectors actually see.

1. **Kill the formulaic frames.** `not just X but Y`, `serves as`, `plays a
   crucial role`, `it is important to`, `this ensures`, `in today's`, `when it
   comes to`, `more than just`, `at the end of the day`. These are produced as
   whole phrases, so they carry almost no conditional information — which is
   exactly what a curvature detector scores as machine-like. Zero tolerance.

2. **De-nominalise and de-Latinise.** "The implementation of evidence-proofing
   criteria" → "proofing the evidence". Cut the `-tion/-ment/-ance/-ity` chain
   and the nine-letter words. This is the single largest lexical lever, because
   abstract nouns are the most predictable continuation after an abstract noun.

3. **Drop the over-selected vocabulary.** `utilise`→`use`, `facilitate`→`help`,
   `leverage`→`use`, `robust`→`solid`, `comprehensive`→`full`, `pivotal`→
   `central`, `underscore`→`show`, `myriad`→`many`, `streamline`→`tidy`. Repeat
   a plain noun where a human would repeat it. Never force a synonym for variety
   — forced variety is its own tell, and in domain text it corrupts the term.
   Keep the term of art even when it is on the list.

4. **Break the rhetorical template.** Three shapes account for most machine
   paragraphs: the counted enumeration ("four things matter: a, b, c, d"), the
   tricolon ("X, Y, and Z" as the default rhythm), and the gloss clause that
   appends an interpreter to every claim. Vary paragraph length by 2x. Open some
   paragraphs mid-thought, some on a constraint, some on a fact. Do not end every
   paragraph on a verdict.

5. **Change what the prose does.** One layer per section: claim → mechanism →
   limitation; rule → exception; or name the objection and answer it. Adding a
   consequence ("miss one and there is nothing to test") does more than
   rearranging adjectives, and it is not padding — it is the part the reader
   needed.

6. **Ground it, or say you did not.** Names, numbers, dates, a real situation,
   the writer's actual position — only where the genre allows and the input
   supports it. **Never invent an anecdote, a number, a date, or an experience.**
   If grounding would require fabrication, skip the move and say so in the
   report. Fabricated specificity is the one failure that cannot be corrected
   later, and detectors that search the web (and humans who know the domain) both
   catch it.

7. **Controlled imperfection.** A fragment for emphasis. One mild filler per few
   hundred words. One sentence that runs slightly uneven. Restraint: forced
   irregularity flags as hard as forced smoothness, and a sentence that exists
   only to be short is worse than no sentence.

### 4. Critique

Re-run the profiler. Score every check. Then run two integrity checks that the
counters cannot do.

- **Insertion check.** Diff the output against the input for content that was
  not there. Any number, name, citation, date or example the input did not carry
  is a fabrication unless the user supplied it. This is the failure mode that put
  the worst humanizers in DAMAGE's bottom tier, and it is the one no later edit
  can repair.
- **Register check.** Long-word share and mean sentence length within the level's
  budget of the input. A rewrite that lifts a plain memo into graduate prose has
  imposed a register, and the imposition reads as machine-made on its own.

Then reread for the anti-patterns below. Judge against the table, not against the
feeling that it "sounds human" — the feeling is what produced the last draft.

### 5. Revise

Fix only the spans that failed. Do not run a second full rewrite; a fresh pass
over already-humanised text is how you get the over-corrected, chaotic output
that flags worse than the original. Three iterations maximum, and re-humanising
already-humanised text counts as one of them. If a check still misses at three,
report it as residual risk rather than mangling the prose to reach a number.

### 6. Report

Short.

- Level and tone, and whether the tone was inferred.
- What changed structurally, concretely: "split three run-ons, moved the
  qualifier in ¶2, replaced eleven formal verbs, merged two summary paragraphs".
- Which surface tells were present, and which are still there on purpose.
- Signal table, before and after, including checks you did not fix.
- Which fixed tells carry detector signal and which were reader-only.
- Residual risk: which checks still miss, and why.
- Anything you declined to invent.
- If the user has a standing preference to write the result to a file (e.g.
  `out.txt`), write it there as well as showing it. In file mode change prose
  only: keep code blocks, commands, paths, YAML front matter, data and link
  targets untouched.

Detect mode: signals, anti-patterns present, plain verdict, no rewrite.

## Long documents

Chunking decisions change the result more than any single sentence edit.

- Split on paragraph boundaries, never mid-sentence, and never inside a code
  block, table or list.
- Profile each chunk, not just the whole. A 20,000-word mean hides the one flat
  section that reads machine-made.
- Keep one term list for the whole document, so the same idea is not renamed
  three ways across chunks. Repetition across sections is correct; synonym
  variety across sections is the tell.
- One language per pass. Translate first, then humanise. Mixed-language input
  produces mixed-register output.
- Do not re-humanise a chunk that already passed.

## The anti-patterns

1. **Synonym churn.** Every word different, structure identical. Detectors read
   it as engineered, because it is. This is the rules-based humanizer in one
   sentence.
2. **Perfect grammar everywhere.** No fragments, no repetition, no friction.
   Statistically clean is statistically suspicious.
3. **Flat tone.** One register throughout. Humans shift when they get interested,
   annoyed, or precise.
4. **Overcorrection.** Chasing variance until the text is chaotic. Text that is
   jagged on purpose reads as machine-made with a thesaurus.
5. **Checkbox fluency.** Every number green while the prose still does the same
   rhetorical job it did before. This is the failure mode of the earlier version
   of this skill: it hit its own targets and still got flagged, because the
   targets were the wrong ones. Passing the rubric is necessary, not sufficient —
   the rubric has to be calibrated against human text or it is measuring nothing.
6. **Garbage insertion.** Hallucinated citations, stray tokens, duplicated
   fragments, a sentence that no longer parses. The bottom-tier humanizer failure,
   and the only one that a reader will treat as proof the text was never read.

## Worked example

Input (balanced, standard tone):

> Artificial intelligence has significantly transformed the landscape of modern
> education. It has enabled personalized learning experiences for students across
> various institutions. Furthermore, it has streamlined administrative processes
> and reduced operational overhead. Moreover, it has facilitated the development
> of adaptive assessment systems that respond to individual needs. Additionally,
> it has improved accessibility for learners with diverse requirements. In
> conclusion, AI represents a pivotal advancement in educational technology.

Before: stdev 1.8 (target 6.0), short_share 0.0, ai_lexis 3 words, summary-capped
100%, and no tricolons at all. The shape checks that passed did not save it: the
failures here are lexical and rhetorical, not rhythmic. Surface: four
transition-led openers, one *In conclusion* cap, `landscape` / `pivotal` /
`streamlined`, and a five-item list that is really one claim repeated.

Output:

> AI changed how classrooms run. Not evenly, and not the way the marketing
> suggests.
>
> The clearest gain is personalisation: a student who stalls on fractions gets a
> different next question than one who stalls on grammar, and the system
> recalibrates after every wrong answer instead of waiting for a term-end exam to
> reveal that the whole class missed the same concept. Adaptive assessment does
> that mechanically. It is also where the failures live, because a model that
> misreads the stall drills the wrong skill with great confidence.
>
> Administrative load dropped too, in institutions willing to rebuild their
> processes around it. Everyone else kept the old forms and put a chatbot on top.

After: stdev 13.6, short_share 0.29, ai_lexis 0, formulaic 0, no transitions, no
scored check missed.

What changed: six sentences to seven, one paragraph to three. Five
transition-led sentences became one short claim, one long mechanism sentence and
two short judgements. `significantly`, `landscape`, `streamlined`, `pivotal`
deleted rather than replaced. The closing summary line was removed, so the last
paragraph ends on a fact instead of a verdict. Nothing factual was added — the
qualification in ¶2 was already implicit in "respond to individual needs".

## Limits

Read this before promising anyone anything.

- **Formal registers are a false-positive engine.** Human academic and legal
  writing is low in burstiness and high in nominalisation for good reasons.
  Detector output on a specification or a paper is close to noise. There is no
  rhythm trick that rescues it, because the text is not wrong to look like that.
  Tell the user plainly and improve the prose for its readers instead of chasing
  a score.
- **Detectors are biased against second-language writers.** Liang et al.
  (Patterns, 2023) found seven detectors flagged 61.22% of TOEFL essays as
  AI-generated while scoring native-speaker essays near-perfectly, because
  perplexity tracks language proficiency. So "make this look less AI" aimed at a
  non-native writer is a request to punish a legitimate voice. Decline the
  framing once and offer the clarity pass instead.
- **Humanizing is not a guarantee.** A detector trained with humanizer
  augmentation still caught 93.2% of adversarially humanized text at a 5%
  false-positive rate (DAMAGE, 2025). TH-Bench (Zheng et al., 2025) scores these
  attacks on evasion *and* text quality *and* cost, because the three trade
  against each other.
- **Watermarks.** Google's SynthID survives mild edits, cropping, and changing a
  few words, and its confidence drops sharply after thorough rewriting or
  translation (DIPPER paraphrase: 87.6% → 5.4% detection at 5% FPR). So
  rewriting does work — but a watermark is evidence of provenance, not a style
  judgement, and stripping it is a different act from making prose readable. Do
  not treat it as a formatting problem.
- **Retrieval is a defence.** Detectors that search the web will find text copied
  close to its source no matter how it is rewritten. Do not rewrite to hide
  copying.
- **Vendor numbers are marketing.** "99.8% bypass", "6 million users" and
  "passes Turnitin" are claims on a sales page, not measurements. The independent
  audits partly support the evasion claim and contradict the quality implication
  that comes attached to it.
- **Never fabricate** facts, citations, data, dates, or experience to look human.
- **Never alter a claim, number, name, or citation.** Restructure around them,
  and when a term of art collides with the vocabulary list (`onboarding journey`
  in a spec), keep the term — the flag is a false positive.
- **Never claim text "passes GPTZero"** or quote a detector percentage. The
  table is a rubric. Say what was measured and what was not: fourteen checks,
  calibrated against human controls, and no access to the detector that flagged
  it.
- If the ask is to disguise authorship of work that is not the requester's — a
  submitted essay, a colleague's report — decline the disguise and offer the
  clarity pass instead. Once.

## Related skills

`humanizer` owns the full catalogue of surface patterns and the vocabulary for
them: 26 numbered tells with before/after examples, strength markings, and the
formatting rules. Stage 2 here is the detection-weighted subset, not a
replacement, and the two must not drift into two vocabularies for one idea.

- Run `humanizer` when the job is prose quality: a document that reads badly,
  a style pass, a formatting cleanup.
- Run this skill when the job is detection, or when quality and detection are
  both in scope and the order of work matters.
- When both run, do `humanizer` first and stage 2 here second, so the surface is
  clean before the structural rewrite disturbs it again.

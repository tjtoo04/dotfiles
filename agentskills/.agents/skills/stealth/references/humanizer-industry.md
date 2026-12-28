# The humanizer industry: what the tools do, and what the audits found

Evidence file for `SKILL.md`. Two parts: what the commercial tools actually
implement, and what independent testing says about it. Keep the two apart — the
vendors are the best available description of the technique space and the worst
available description of whether it works.

## 1. The vendor pipeline

HumanizerAI (`humanizerai.com`) is representative of the category. Public API
documented at `/docs/api`; the same operations ship as a Claude Code / Codex
skill pack (`humanizerai/agent-skills`) and an MCP server.

**Endpoints.** `POST /v1/detect`, `POST /v1/humanize`, `GET /v1/credits`.

**Detect response** returns a 0-100 score, a verdict, and these metrics:

| metric | note |
|---|---|
| `perplexity` | lower = more machine-like, on their scale |
| `burstiness` | sentence-length variance |
| `readability` | index score |
| `satPercent` | not defined in public docs |
| `simplicity` | vocabulary difficulty |
| `ngramScore` | repeated n-gram score |
| `averageSentenceLength` | words per sentence |

**Intensity levels.** `light` (subtle, preserves style), `medium` (default,
balanced), `aggressive` (documented as "maximum detector bypass. Text becomes
shorter and simpler"). The last clause is the vendor admitting the trade: bypass
mode buys evasion with content.

**Humanize response** returns `humanizedText` plus `score: {before, after}`. That
before/after pair is the whole design: the tool exists to be run in a loop until
the score drops.

**Operating advice from their own guides.** Feed complete paragraphs so the model
has context. Process long documents in sections. Keep one language per pass.
Re-run if the score stays above threshold. Add personal detail *after*
humanizing.

**Claims on the sales pages.** 99.8% bypass rate, 6 million users, 50+ languages,
works on Turnitin / GPTZero / Originality / Copyleaks / ZeroGPT / Winston. Treat
all of it as marketing. The one claim with independent support is the weakest
one: rewriting does move detector scores (see §2).

**Domain note.** `humanizerai.pro` resolves in DNS but serves no valid TLS
certificate and no content; `humanizerai.com` is the operating site, and the
agent-skills repo and API docs both point there. Same family, different host.

## 2. What the audits found

### DAMAGE (Masrour, Emi, Spero — Pangram Labs, arXiv:2501.03437, Jan 2025)

Manual audit of 19 humanizers and paraphrasers, plus a detector trained with
humanizer augmentation.

**Transformation modes observed:**

- *Synonym substitution only* (rules-based tools). Strongly grounded in the
  source, but the sentence structure — and with it the conditional probability
  structure — is untouched.
- *Sentence and paragraph rewording* (LLM-based tools). Weakly grounded. Some
  add sentences that were not present; some delete redundant ones.
- *Register imposition.* Many tools write exclusively at one level: academic and
  formal, or elementary/middle/high school. The better ones adopt the input's
  level.
- *Insertion of nonsense.* Hallucinated citations, inline comments, stray tokens,
  fragments of unrelated source (`CGSizeMake pp 18-23`, `(??????)`).

**Three tiers**, classified on faithfulness and fluency only (not on evasion):

| tier | behaviour | fluency win rate vs original |
|---|---|---|
| L1 | preserves tone, vocabulary level, complexity | 26.0% |
| L2 | degrades quality, preserves intent | 14.67% |
| L3 | nonsense, broken sentences, distorted meaning | 2.67% |

Win rate = how often GPT-4o judged the humanized sample more coherent than the
original. **Every tier is more likely to make the text worse than better.** That
is the ceiling of the tool-only approach.

**Detector robustness.** Training with L1-humanizer augmentation preserved a low
false-positive rate while improving recall. Against a detector-specific
adversarial attack, the detector still caught 93.2% of humanized AI text at a 5%
false-positive rate. So: humanizers beat untrained detectors, and lose to a
detector that has seen them.

**Watermark removal.** SynthID detection at 5% FPR: 87.6% before DIPPER
paraphrase, 5.4% after. At 1% FPR: 66.5% → 1.5%. Humanizing does strip
watermarks, reliably.

### TH-Bench (Zheng et al., arXiv:2503.08708, Mar 2025)

Benchmark for humanization-as-attack: 6 attacks × 13 detectors × 6 datasets, 19
domains, 11 LLMs. Scores three axes at once — evasion effectiveness, text quality,
computational cost. Useful as a frame: these three trade against each other, and
a tool that reports only the first is reporting one third of the result.

### Liang et al., *GPT detectors are biased against non-native English writers*
(Patterns, 2023; arXiv:2304.02819)

Seven detectors, native and non-native essays. Over half of TOEFL essays
(61.22%) were classified AI-generated; native-speaker essays scored near-perfect.
All seven unanimously flagged 19% of the TOEFL set. Mechanism: detectors score
perplexity, which correlates with lexical richness, syntactic complexity and
proficiency — so the bias is structural, not a bug. The same paper shows simple
prompting shifts the score, which is why the detectors should not be used
evaluatively.

### Chicago BFI working paper 2025-116, *Artificial Writing and Automated Detection*

Audits Pangram, OriginalityAI, GPTZero and a RoBERTa baseline across topics,
lengths and models (GPT-4.1, Claude Opus 4 / Sonnet 4, Gemini 2.0 Flash), and
re-scores AI passages through the StealthGPT rewrite endpoint. Introduces
"policy caps" as the right way to pick a detector threshold. Their conclusion on
humanizers matches DAMAGE: the rewrite moves the score, and the detectors'
behaviour under it varies more than their headline accuracy suggests.

### Background methods cited in `SKILL.md`

| work | what it supports |
|---|---|
| Bao et al., Fast-DetectGPT (ICLR 2024) | detection as conditional-probability curvature |
| Hans et al., Binoculars (ICML 2024) | cross-perplexity ratio between two models |
| Krishna et al., DIPPER (NeurIPS 2023) | discourse-level paraphrase evades detection; 70.3% → 4.6% DetectGPT accuracy at 1% FPR |
| Cheng et al. (2025) | detector-guided paraphrase beats plain paraphrase; plain paraphrase can raise detection |
| Dugan et al., RAID (ACL 2024) | feature-based detectors are the fragile ones |
| Nicks et al. (2024) | DPO with a detector as negative reward; source of the Fluency Win Rate metric |
| Weber-Wulff et al. (2023) | commercial detector accuracy varies widely and is often poor |
| Google DeepMind, SynthID (2024) | watermark scheme; paraphrase removes it |

## 3. What to take from each side

**Take from the vendors:**

- the loop: measure → rewrite → re-measure → stop at a threshold
- the intensity ladder, as a content budget rather than a magic setting
- chunking: paragraphs as units, one language per pass, no re-processing of
  chunks that already pass
- the admission that aggressive mode shortens and simplifies

**Discard from the vendors:**

- perplexity and burstiness as the optimisation target
- synonym substitution as a technique
- imposing one register on every input
- the bypass percentage, and any promise built on it

**Take from the audits:**

- the transformation taxonomy, as a list of failure modes to check against
- the fluency win rates, as the honest ceiling of the approach
- the 93.2% adversarial detection figure, as the reason never to promise a result
- the second-language bias, as a reason to refuse the framing rather than chase
  the score

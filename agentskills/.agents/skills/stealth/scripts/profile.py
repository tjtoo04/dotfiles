#!/usr/bin/env python3
"""Measure the signals AI detectors key on.

Two families of signal, in order of how much they matter:

1. Lexical predictability. Fast-DetectGPT and Binoculars score a text by
   conditional-probability curvature: how close each word sits to the peak of
   the model's distribution given what came before. Formulaic constructions,
   nominalisations and over-selected vocabulary all sit near that peak. This is
   what the neural detectors actually measure.
2. Rhythm and shape. Sentence-length variance, opening diversity, paragraph
   template. Weaker signal (it is the GPTZero marketing framing, not the
   literature's strongest feature) but cheap to check and easy to fix.

Usage: python3 profile.py draft.txt
       cat draft.txt | python3 profile.py
       python3 profile.py --json draft.txt
       python3 profile.py --register formal draft.txt
"""

import json
import re
import sys
from statistics import mean, pstdev

TRANSITIONS = [
    "additionally", "moreover", "furthermore", "in addition", "however",
    "therefore", "thus", "consequently", "overall", "in conclusion",
    "firstly", "secondly", "thirdly", "finally", "notably", "importantly",
    "indeed", "ultimately", "in short", "to sum up", "as a result",
    "on the other hand", "in summary", "similarly", "likewise",
]

SUMMARY_MARKERS = (
    "in conclusion", "overall", "ultimately", "in short", "to sum up",
    "in summary", "all in all", "the bottom line",
)

# Words models over-select. Dict so the report can name the plainer substitute
# instead of just flagging a count. Stylometric work on LLM output consistently
# puts a small set of content words well above human base rates.
LEXIS = {
    "pivotal": "central", "crucial": "needed", "vital": "needed",
    "robust": "solid", "comprehensive": "full", "seamless": "smooth",
    "leverage": "use", "utilise": "use", "utilize": "use",
    "facilitate": "help", "facilitates": "helps", "delve": "look at",
    "realm": "area", "landscape": "field", "underscore": "show",
    "underscores": "shows", "testament": "sign", "myriad": "many",
    "holistic": "whole", "paradigm": "model", "foster": "build",
    "fosters": "builds", "intricate": "detailed", "paramount": "essential",
    "meticulous": "careful", "bolster": "support", "interplay": "interaction",
    "nuanced": "subtle", "multifaceted": "many-sided", "notable": "worth noting",
    "significantly": "much", "substantial": "large", "substantially": "largely",
    "cutting-edge": "new", "transformative": "big", "unprecedented": "new",
    "profound": "deep", "elevate": "raise", "empower": "let",
    "streamline": "tidy", "optimize": "improve", "optimise": "improve",
    "prioritise": "put first", "prioritize": "put first",
    "ecosystem": "set of tools", "journey": "process", "underpin": "support",
    "underpins": "supports", "delineate": "mark out", "encompass": "cover",
    "encompasses": "covers", "necessitates": "needs", "leverage's": "use",
    "cornerstone": "basis", "hallmark": "sign", "spearhead": "lead",
    "harness": "use", "harnessing": "using", "unlock": "open up",
    "unlocking": "opening up", "dive": "look", "tapestry": "mix",
}

# Constructions, not words. Each is a phrase the model produces whole, so it
# carries almost no conditional information -- exactly what curvature detectors
# score as machine-like.
FORMULAIC = [
    (r"\bnot\s+(just|only)\b[^.!?]{0,90}\bbut\b", "not only X but Y"),
    (r"\bisn'?t\s+(just\s+)?\w+[^.!?]{0,50},?\s+it'?s\b", "it isn't X, it's Y"),
    (r"\b(serves?|serving|served)\s+as\b", "serves as"),
    (r"\b(plays?|played)\s+(a\s+)?(crucial|vital|key|significant|pivotal|central)\s+role\b",
     "plays a ... role"),
    (r"\bin\s+today'?s\b", "in today's"),
    (r"\bwhen\s+it\s+comes\s+to\b", "when it comes to"),
    (r"\bit\s+is\s+(important|worth|essential|crucial|vital)\s+to\b", "it is important to"),
    (r"\ba\s+testament\s+to\b", "a testament to"),
    (r"\bthis\s+(ensures|highlights|underscores|reflects|demonstrates|allows)\b",
     "this ensures/highlights"),
    (r"\b(not|never)\s+merely\b", "not merely"),
    (r"\bmore\s+than\s+just\b", "more than just"),
    (r"\bat\s+the\s+end\s+of\s+the\s+day\b", "at the end of the day"),
    (r"\bin\s+an?\s+(increasingly|rapidly)\b", "in an increasingly"),
    (r"\bthe\s+(fact|reality)\s+that\b", "the fact that"),
]

NUMERAL_WORDS = ("two", "three", "four", "five", "six", "seven", "eight", "nine", "ten")

# Suffixes that turn a verb or adjective into an abstract noun. A rate, not a
# count: "requirement" is fine, six of them in two sentences is not.
NOMINAL = re.compile(r"\b\w{5,}(tion|sion|ment|ance|ence|ity|ness|ism)\b", re.I)

# Thresholds are calibrated against human controls, not pulled from a paper.
# Two human-written documents score stdev 6.8 and 7.9, short_share 0.42 and
# 0.57, ai_lexis 0.0, nominalisation 0.017 and 0.057, long_word_share 0.062
# and 0.138, formulaic 0, glosses 0. A uniform machine paragraph of the same
# length scores stdev 3.2, short_share 0.0, long_word_share 0.358.
#
# Every target here must be passed by those human controls. A check that a
# human fails is not measuring machine-likeness, it is measuring formality --
# and it will send you chasing a number instead of fixing the prose.
#
# long_share and specificity are reported but NOT scored: both human controls
# miss long_share, and specificity is met by any text that names a document.
# They are diagnostics, not gates.
TARGETS = {
    "stdev_words": (6.0, "min"),
    "short_share": (0.15, "min"),
    "opening_diversity": (0.70, "min"),
    "top_transition_count": (2, "max"),
    "summary_capped_share": (0.60, "max"),
    "ai_lexis_per100": (1.0, "max"),
    "nominalisation_rate": (0.07, "max"),
    "long_word_share": (0.22, "max"),
    "formulaic_hits": (0, "max"),
    "counted_enumeration_per10sent": (1.0, "max"),
    "em_dash_per100": (0.5, "max"),
    "gloss_per10sent": (1.5, "max"),
    "tricolon_per10sent": (1.0, "max"),
    "prep_opening_share": (0.35, "max"),
}

# Formal registers legitimately run more abstract and more Latinate, and are
# a known false-positive engine for exactly that reason. Loosen the shape
# targets, keep the formulaic ones strict -- a policy document still has no
# reason to say "plays a crucial role".
REGISTER_OVERRIDES = {
    "formal": {
        "ai_lexis_per100": (1.5, "max"),
        "nominalisation_rate": (0.10, "max"),
        "long_word_share": (0.28, "max"),
    },
    "academic": {
        "ai_lexis_per100": (1.5, "max"),
        "nominalisation_rate": (0.11, "max"),
        "long_word_share": (0.30, "max"),
    },
    "casual": {
        "nominalisation_rate": (0.05, "max"),
        "long_word_share": (0.16, "max"),
    },
}


def sentences(text):
    out = []
    for para in re.split(r"\n\s*\n", text.strip()):
        para = " ".join(para.split())
        if not para:
            continue
        for s in re.split(r"(?<=[.!?])\s+", para):
            s = s.strip()
            if s:
                out.append(s)
    return out


def words(s):
    return re.findall(r"[A-Za-z0-9'’-]+", s)


def strip_lead(s):
    """Drop a leading connector so openings are compared on real subject matter."""
    low = s.lower()
    for t in TRANSITIONS:
        if low.startswith(t):
            return re.sub(r"^\W*" + re.escape(t) + r"[\s,]*", "", s, flags=re.I)
    return s


def opening_key(s):
    return " ".join(w.lower() for w in words(strip_lead(s))[:2])


def starts_with(s, markers):
    low = s.lower().lstrip("\"'(")
    return any(low.startswith(m) for m in markers)


def count_formulaic(text):
    found = []
    for pattern, label in FORMULAIC:
        for _ in re.finditer(pattern, text, re.I):
            found.append(label)
    return found


def count_counted_enumeration(text):
    """'Settle five things up front: ...' -- announcing a count then listing it."""
    n = 0
    for num in NUMERAL_WORDS:
        n += len(re.findall(r"\b" + num + r"\b[^.:;]{0,60}:", text, re.I))
    return n


def count_tricolons(text):
    """Exactly two commas then 'and': A, B, and C. A five-item list is a list,
    not a tricolon, and a comma splice is not a tricolon either -- both need to
    stay out of the count or the fix chases a phantom."""
    pat = (r"\b[\w'’-]+(?:\s+[\w'’-]+){0,3},\s+[\w'’-]+(?:\s+[\w'’-]+){0,3},\s+and\s+"
           r"[\w'’-]+(?:\s+[\w'’-]+){0,3}")
    return len(re.findall(pat, text))


def count_glosses(text):
    """Trailing clauses that explain the clause before them. The single most
    reliable 'this was generated' tell in expository prose: every claim arrives
    with its own interpreter attached."""
    pats = [
        r",\s+which\s+(is|makes|means|reads|leaves|puts)",
        r",\s+(meaning|suggesting|reflecting|implying|signalling|signaling)\b",
        r"[—–]\s*(it|they|this|that|which)\b",
        r":\s*(it|they|this|that)\b",
    ]
    return sum(len(re.findall(p, text, re.I)) for p in pats)


def prep_opening_share(sents):
    """Sentences that open with a prepositional/adverbial phrase before the
    subject. One or two is voice; a pattern of them is a template."""
    pat = re.compile(
        r"^(In|On|At|For|With|Under|Across|Within|After|Before|By|Through|Despite|Given|"
        r"Because|Since|While|During|Among|Between|Against)\b[^.!?]{0,60},",
        re.I,
    )
    return sum(1 for s in sents if pat.match(s)) / len(sents)


def specificity(text):
    """Names, numbers, contractions, first person. Human prose, even formal
    prose, points at things. Counts per 100 words."""
    numerals = len(re.findall(r"\d", text))
    contraction = len(re.findall(r"\b\w+'(t|re|ll|ve|d|m)\b", text))
    first_person = len(re.findall(r"\b(I|we|our|us|my|me|we're|we've)\b", text))
    # Capitalised tokens that are not sentence-initial and not the pronoun I.
    proper = 0
    for sent in sentences(text):
        toks = sent.split()
        for tok in toks[1:]:
            clean = tok.strip("\"'(),.;:")
            if clean and clean[0].isupper() and clean != "I":
                proper += 1
    return numerals + contraction + first_person + proper


def profile(text, register="standard"):
    sents = sentences(text)
    paras = [p for p in re.split(r"\n\s*\n", text.strip()) if p.strip()]
    if not sents:
        return None

    lens = [len(words(s)) for s in sents]
    n = len(sents)
    toks = words(text)
    ntok = len(toks) or 1

    openings = [opening_key(s) for s in sents]
    counts = {}
    for s in sents:
        if starts_with(s, TRANSITIONS):
            for t in TRANSITIONS:
                if s.lower().lstrip("\"'(").startswith(t):
                    counts[t] = counts.get(t, 0) + 1
                    break

    para_sent_counts = [len(sentences(p)) for p in paras]
    summary_capped = sum(
        1 for p in paras if sentences(p) and starts_with(sentences(p)[-1], SUMMARY_MARKERS)
    )

    lexis = sorted({w for w in LEXIS if re.search(r"\b" + re.escape(w) + r"\b", text, re.I)})
    formulaic = count_formulaic(text)

    return {
        "sentences": n,
        "paragraphs": len(paras),
        "words": len(toks),
        "mean_words": round(mean(lens), 1),
        "stdev_words": round(pstdev(lens), 1),
        "min_words": min(lens),
        "max_words": max(lens),
        "short_share": round(sum(1 for x in lens if x <= 8) / n, 2),
        "long_share": round(sum(1 for x in lens if x >= 30) / n, 2),
        "opening_diversity": round(len(set(openings)) / n, 2),
        "top_transition_count": max(counts.values()) if counts else 0,
        "transitions_used": sum(counts.values()),
        "summary_capped_share": round(summary_capped / len(paras), 2) if paras else 0.0,
        "paragraph_balance": round(pstdev(para_sent_counts), 2) if len(paras) > 1 else 0.0,
        "ai_lexis_hits": len(lexis),
        "ai_lexis_words": lexis,
        "ai_lexis_per100": round(len(lexis) * 100 / ntok, 2),
        "nominalisation_rate": round(len(NOMINAL.findall(text)) / ntok, 3),
        "long_word_share": round(sum(1 for w in toks if len(w) >= 9) / ntok, 3),
        "formulaic_hits": len(formulaic),
        "formulaic_found": sorted(set(formulaic)),
        "counted_enumeration": count_counted_enumeration(text),
        "counted_enumeration_per10sent": round(count_counted_enumeration(text) * 10 / n, 2),
        "em_dash_per100": round(text.count("—") * 100 / ntok, 2),
        "gloss_count": count_glosses(text),
        "gloss_per10sent": round(count_glosses(text) * 10 / n, 2),
        "tricolon_count": count_tricolons(text),
        "tricolon_per10sent": round(count_tricolons(text) * 10 / n, 2),
        "prep_opening_share": round(prep_opening_share(sents), 2),
        "specificity_per100": round(specificity(text) * 100 / ntok, 2),
        "register": register,
    }


def targets_for(register):
    merged = dict(TARGETS)
    merged.update(REGISTER_OVERRIDES.get(register, {}))
    return merged


def verdict(p, register="standard"):
    rows = []
    for key, (target, direction) in targets_for(register).items():
        val = p[key]
        ok = val >= target if direction == "min" else val <= target
        rows.append((key, val, f"{direction} {target}", "PASS" if ok else "FAIL"))
    return rows


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    register = "standard"
    for i, a in enumerate(sys.argv):
        if a == "--register" and i + 1 < len(sys.argv):
            register = sys.argv[i + 1]
            args = [x for x in args if x != register]

    if args:
        try:
            with open(args[0], encoding="utf-8") as fh:
                text = fh.read()
        except OSError as exc:
            print(f"cannot read {args[0]}: {exc.strerror}", file=sys.stderr)
            return 1
    else:
        text = sys.stdin.read()

    p = profile(text, register)
    if p is None:
        print("no sentences found")
        return 1

    if "--json" in sys.argv:
        print(json.dumps({"signals": p, "checks": verdict(p, register)}, indent=2))
        return 0

    print(f"sentences {p['sentences']}  paragraphs {p['paragraphs']}  "
          f"words {p['words']}  register {register}")
    if p["sentences"] < 10:
        print("small sample: share-based checks are noisy below 10 sentences")
    print(f"mean {p['mean_words']}  stdev {p['stdev_words']}  "
          f"range {p['min_words']}-{p['max_words']}")
    print()
    for key, val, target, mark in verdict(p, register):
        print(f"{mark}  {key:<22} {val:<7} target {target}")

    if p["ai_lexis_words"]:
        print("\nover-selected words: " + ", ".join(p["ai_lexis_words"]))
        suggestions = [f"{w}->{LEXIS[w]}" for w in p["ai_lexis_words"][:8]]
        print("try: " + ", ".join(suggestions))
    if p["formulaic_found"]:
        print("formulaic frames: " + "; ".join(p["formulaic_found"]))
    if p["transitions_used"]:
        print(f"transitions used: {p['transitions_used']} "
              f"(most repeated {p['top_transition_count']})")
    if p["gloss_count"] or p["tricolon_count"] or p["counted_enumeration"]:
        print(f"glosses {p['gloss_count']}  tricolons {p['tricolon_count']}  "
              f"counted-enumerations {p['counted_enumeration']}")
    print(f"diagnostics (not scored, human prose misses them too): "
          f"long_share {p['long_share']}  specificity_per100 {p['specificity_per100']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

// Every number the SEO and AI-answer checks use lives here, with the reason
// beside it. Rule functions read these values and never hold a literal.
// The scores are editorial heuristics, never a ranking prediction.
export const SCORING_RULES = {
  language: {
    // Below this share of Latin letters the text is mostly another script, so
    // English-only wording rules step aside instead of failing the draft.
    minLatinShare: 0.9,
    // Plain English prose is roughly 15-20% function words; Latin-script
    // Hinglish stays far below, so 5% separates the two.
    minFunctionWordShare: 0.05,
    // Chinese, Japanese, Thai and similar scripts have no spaces, so counts of
    // "words" mean nothing; word-count rules are skipped above this share.
    maxUnspacedShare: 0.3,
    // Those scripts need about half as many characters as Latin text to fill
    // the same width in a search result, so title and description limits halve.
    unspacedLengthFactor: 0.5,
  },
  topicPlacement: {
    weight: 26, // The most direct on-page signal, so the largest SEO weight.
    places: 4, // Title, opening, a subheading and the search description.
    openingWords: 100, // "The opening" is the first 100 words readers see.
  },
  title: {
    weight: 10,
    minChars: 20, // Shorter titles rarely say what the page is about.
    maxChars: 65, // Google usually cuts titles near 60-65 characters.
    partial: 0.5, // Right length or names the topic, but not both.
  },
  searchDescription: {
    weight: 8,
    minChars: 70, // Shorter descriptions leave Google free to write its own.
    maxChars: 160, // Longer ones are usually cut in the result.
    hardMaxChars: 320, // The field's own limit; nothing beyond it can be saved.
    partial: 0.4, // Wrong length but written: better than blank, not a pass.
    missingTopic: 0.6, // Right length, but never names the topic.
  },
  headings: {
    weight: 8,
    wordsPerH2: 300, // About one H2 section per 300 words keeps pages scannable.
    problemPenalty: 0.25, // Each hierarchy problem (skipped level, body H1).
  },
  altText: {
    weight: 5,
    minChars: 8, // Shorter alt text cannot describe an image; half for unspaced scripts.
  },
  listTable: {
    weight: 5, // A list or table helps readers and answer engines scan.
    minItems: 2, // One bullet point is a sentence, not a list.
  },
  ownLinks: {
    weight: 8,
    wordsPerLink: 400, // One link to your own pages per 400 words, at least one.
  },
  sourceLinks: {
    seoWeight: 8,
    aeoWeight: 12, // AI answers lean on cited sources more than classic SEO.
    wordsPerLink: 500, // One outside source per 500 words, at least one.
  },
  readability: {
    weight: 12,
    maxAvgSentenceWords: 22, // Longer average sentences are hard to follow.
    maxParagraphWords: 120, // A wall of text loses readers.
    maxParagraphSentences: 5, // More than five sentences should be split.
    sentenceShare: 0.5, // Half of the credit is sentence length, half paragraphs.
  },
  filler: {
    weight: 10,
    zeroAtPerThousand: 3, // Three or more hits per 1000 words earns nothing.
    maxListed: 3, // Show up to three matched phrases so the writer can find them.
  },
  directAnswer: {
    weight: 15,
    minWords: 15, // Under this the opening cannot answer anything.
    maxWords: 90, // Over this it is too long to be quoted on its own.
    missingTopic: 0.5, // Right length but never names the topic.
  },
  questionSections: {
    weight: 15,
    target: 2, // Two answered question sections show a real question-led page.
    minAnswerWords: 20, // A shorter answer is not self-contained.
    maxAnswerWords: 90, // A longer first paragraph is not a quotable passage.
  },
  definition: {
    weight: 10, // "X is ..." sentences are what answer engines quote first.
  },
  facts: {
    weight: 10,
    wordsPerBlock: 300,
    perBlock: 1, // At least one number-bearing sentence per 300 words.
  },
  entities: {
    weight: 5,
    minCount: 2, // Two distinct named things show the text is specific.
  },
  author: { weight: 10 },
  freshness: { weight: 5 },
  faq: {
    weight: 3, // Google rarely shows FAQ rich results now, so a small check.
    minAnswerWords: 8, // Shorter text under a question does not answer it.
    answeredSectionsInstead: 3, // Three answered question sections replace it.
  },
  briefQuestions: {
    weight: 20,
    minAnswerWords: 15, // Less than a sentence or two is not an answer.
    // The brief panel lists this many; the score never asks for questions the
    // writer cannot see.
    maxQuestions: 10,
  },
  caps: {
    minWords: 100, // Too little text to judge, whatever the checks say.
    shortDraft: 30,
    stuffing: 40,
    copied: 30,
    // Eight uses, over 4% of all words and over twice a natural 2%. The
    // server refuses "Publish now" with the same numbers
    // (backend/internal/sitepublish/stuffing.go). Change both together.
    stuffingUses: 8,
    stuffingShare: 0.04,
    naturalShare: 0.02,
    // Copied: a fifth of the draft's 8-word runs, and at least four of them.
    copiedRuns: 4,
    copiedShare: 0.2,
  },
  // Search brief checks: each compares the draft with what Google shows for
  // the topic. Applies only while a brief for the same topic is loaded.
  briefTerms: {
    coverageWeight: 15, // Using the terms most top pages share.
    rangeWeight: 5, // Not repeating them far beyond what top pages do.
    scored: 10, // The ten terms the most pages use.
  },
  briefDepth: {
    weight: 10,
    // Without competitor lengths, a broad range that flags only very thin pages.
    fallbackLow: 200,
    fallbackHigh: 1800,
  },
  briefSubtopics: {
    weight: 30, // Topics several top pages give their own section.
    minExplanationWords: 15, // A heading needs prose below it to count.
  },
  relatedSearches: {
    weight: 10, // What people search next shows what the page should also answer.
    scored: 8,
  },
  answerFormat: {
    // Google shows a list or table as the featured answer; a page that
    // offers the same shape can be chosen for it.
    weight: 5,
  },
  aiOverview: {
    // Phrases Google's AI Overview uses for the topic: the points an AI
    // answer expects a source page to cover.
    weight: 15,
  },
} as const;

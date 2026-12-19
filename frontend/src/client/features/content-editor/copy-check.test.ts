import { expect, it } from "vitest";
import { copiedFrom } from "./copy-check";

const copied =
  "Small agencies track their clients rankings every single week without spreadsheets or manual exports.";
const own =
  "Our Pune bakery client tested forty landing pages during the monsoon season last year with clear prices.";
const pages = [
  {
    url: "https://www.copier.example/post",
    title: "Copier",
    text: `Intro. ${copied} More text.`,
  },
  {
    url: "https://other.example/",
    title: "Other",
    text: "Nothing in common here at all with the draft text.",
  },
  { url: "not a url", title: "", text: copied.toUpperCase() },
];

it("lists each page that carries a sentence of the draft", () => {
  const result = copiedFrom(`${copied} ${own} Short one.`, pages);
  expect(result.checked).toBe(2);
  expect(result.copied).toBe(1);
  expect(result.pages.map((p) => p.domain)).toEqual([
    "copier.example",
    "not a url",
  ]);
  expect(result.pages[0].sentences).toEqual([copied]);
});

it("finds nothing in original text, an empty draft or no pages", () => {
  expect(copiedFrom(own, pages)).toEqual({ checked: 1, copied: 0, pages: [] });
  expect(copiedFrom("", pages)).toEqual({ checked: 0, copied: 0, pages: [] });
  expect(copiedFrom(copied, []).copied).toBe(0);
});

it("matches across case, punctuation and unicode text", () => {
  const hindi =
    "यह वाक्य हिंदी में लिखा गया है और इसमें आठ से अधिक शब्द हैं जो मिलान के लिए काफी हैं।";
  const result = copiedFrom(hindi, [
    { url: "https://hi.example/", title: "", text: `शुरू ${hindi} अंत` },
  ]);
  expect(result.copied).toBe(1);
});

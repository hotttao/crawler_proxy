import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import * as React from "react";
import * as ReactJSXRuntime from "react/jsx-runtime";
import * as ReactDOM from "react-dom";

const path = "../deploy/0001_platform/dist/media-crawler.js";
const js = readFileSync(path, "utf8");
const panels = [];
const tos = {
  React,
  ReactDOM,
  ReactJSXRuntime,
  registerPanel: (panel) => panels.push(panel),
};
runInNewContext(
  js,
  {
    window: { tos },
    document: { documentElement: { lang: "zh-CN" } },
    setTimeout,
    clearTimeout,
  },
  { timeout: 3000 },
);
assert.equal(panels.length, 1);
assert.equal(panels[0].id, "media-crawler");
assert.equal(panels[0].label(), "Media Crawler");
assert.equal(typeof panels[0].component, "function");
assert.match(js, /window\.tos\.React\b/);
assert.match(js, /window\.tos\.ReactDOM\b/);
assert.doesNotMatch(
  js,
  /MEDIA_AGENT_API_TOKEN|\/crawler-api|\/api\/auth\/me|\/v1\/credentials/,
);
console.log(createHash("sha256").update(js).digest("hex"), path);

import { test } from "node:test";
import assert from "node:assert/strict";
import { dailyDomain, dailyLine, dailyModels, dailyRows, dailyScale, dailyY } from "../ui/daily-view.mjs";

test("daily scale rounds the domain to evenly spaced ticks", () => {
    assert.deepEqual(dailyScale({ min: 0, max: 98.33 }), { min: 0, max: 100, ticks: [0, 20, 40, 60, 80, 100] });
    assert.deepEqual(dailyScale({ min: 0, max: 0.7 }).ticks, [0, 0.2, 0.4, 0.6, 0.8]);
    assert.deepEqual(dailyScale({ min: -3, max: 7 }).ticks, [-4, -2, 0, 2, 4, 6, 8]);
    assert.deepEqual(dailyScale({ min: 0, max: 0 }).ticks, [0, 0.2, 0.4, 0.6, 0.8, 1]);
    assert.deepEqual(dailyScale({ min: 0, max: 0 }, { integer: true }).ticks, [0, 1]);
    assert.deepEqual(dailyScale({ min: 0, max: 3 }, { integer: true }).ticks, [0, 1, 2, 3]);
    const scale = dailyScale({ min: 0, max: 98.33 });
    assert.equal(dailyY(100, scale), 7);
    assert.equal(dailyY(0, scale), 93);
    assert.equal(dailyLine([100, 0], scale).points[0].y, 7);
});

test("daily line keeps zero and negative points and breaks at missing values", () => {
    const line = dailyLine([2, 0, null, -2, 1]);
    assert.deepEqual(line.points, [
        { x: 50, y: 7 }, { x: 150, y: 50 }, null, { x: 350, y: 93 }, { x: 450, y: 28.5 },
    ]);
    assert.equal(line.zero, 50);
    assert.equal(line.path, "M50,7 L150,50 M350,93 L450,28.5");
    assert.deepEqual(dailyLine([0]).points, [{ x: 50, y: 93 }]);
    assert.equal(dailyLine([null]).path, "");
});

test("daily lines share a domain across total and model series", () => {
    const domain = dailyDomain([[10, 4], [5, null]]);
    assert.equal(dailyLine([10, 4], domain).points[0].y, 7);
    assert.equal(dailyLine([5, null], domain).points[0].y, 50);
    assert.equal(dailyLine([5, null], domain).points[1], null);
});

test("daily rows preserve independent totals and incomplete model coverage", () => {
    const usage = { Days: [
        { Date: "2030-01-01", IncompleteSessions: 1,
            Total: { AIU: 3, Requests: 1, Sessions: 1, InputTokens: 10, CacheReadTokens: 4, CacheWriteTokens: 1, OutputTokens: 2 },
            ByModel: [{ Key: "model-a", AIU: 1, Requests: 1, Sessions: 1, InputTokens: 10, CacheReadTokens: 4, CacheWriteTokens: 1, OutputTokens: 2 }] },
        { Date: "2030-01-02", IncompleteSessions: 1,
            Total: { AIU: 2, Requests: 0, Sessions: 1, InputTokens: 0, CacheReadTokens: 0, CacheWriteTokens: 0, OutputTokens: 0 }, ByModel: [] },
    ] };
    assert.deepEqual(dailyModels(usage), ["model-a"]);
    assert.equal(dailyRows(usage, "session")[0].values.tokens, 17);
    assert.equal(dailyRows(usage, "session")[0].values.AIU, 3);
    assert.equal(dailyRows(usage, "session", "model-a")[0].values.AIU, 1);
    assert.equal(dailyRows(usage, "session", "model-a")[1].values, null);
    assert.equal(dailyRows(usage, "session")[1].values.Requests, null);
});

test("incomplete VS Code attributes do not invent zero usage", () => {
    const usage = { Days: [{ Date: "2030-01-01", Total: {
        AIU: 0, Requests: 1, Sessions: 1, PromptTokens: 0, OutputTokens: 0, Incomplete: true,
    }, ByModel: [] }] };
    const row = dailyRows(usage, "vscode")[0];
    assert.equal(row.values.AIU, null);
    assert.equal(row.values.tokens, null);
    assert.equal(row.values.Requests, 1);
    assert.equal(row.values.Sessions, 1);
});

test("VS Code prompt tokens already include cached tokens", () => {
    const usage = { Days: [{ Date: "2030-01-01", Total: {
        AIU: 1, Requests: 1, Sessions: 1, PromptTokens: 100, OutputTokens: 20,
    }, ByModel: [] }] };
    assert.equal(dailyRows(usage, "vscode")[0].values.tokens, 120);
});

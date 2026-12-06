export const DAILY_METRICS = [
    { key: "AIU", label: "AIU" },
    { key: "tokens", label: "Tokens (input + output)" },
    { key: "Requests", label: "API requests" },
    { key: "Sessions", label: "Sessions with usage" },
];

export function dailyModels(daily) {
    return [...new Set((daily?.Days ?? []).flatMap((day) => (day.ByModel ?? []).map((model) => model.Key)))]
        .sort((a, b) => a.localeCompare(b));
}

export function dailyRows(daily, source, model = null) {
    return (daily?.Days ?? []).map((day) => {
        const row = model === null ? day.Total : (day.ByModel ?? []).find((entry) => entry.Key === model);
        const incomplete = source === "session" ? day.IncompleteSessions > 0 : row?.Incomplete === true;
        if (!row) return { date: day.Date, values: incomplete ? null : { AIU: 0, tokens: 0, Requests: 0, Sessions: 0 }, incomplete };
        const prompt = source === "session"
            ? row.InputTokens + row.CacheReadTokens + row.CacheWriteTokens : row.PromptTokens;
        const fields = [row.AIU, row.Requests, row.Sessions, prompt, row.OutputTokens];
        if (!fields.every(Number.isFinite)) return { date: day.Date, values: null, incomplete: true };
        const uncertainZero = (value) => incomplete && value === 0 ? null : value;
        return {
            date: day.Date, incomplete,
            values: {
                AIU: uncertainZero(row.AIU), tokens: uncertainZero(prompt + row.OutputTokens),
                Requests: source === "session" ? uncertainZero(row.Requests) : row.Requests,
                Sessions: row.Sessions,
            },
        };
    });
}

export function dailyDomain(series) {
    let min = 0;
    let max = 0;
    for (const values of series) {
        for (const value of values) {
            if (!Number.isFinite(value)) continue;
            min = Math.min(min, value);
            max = Math.max(max, value);
        }
    }
    return { min, max };
}

// Expands a domain to round tick boundaries (1, 2, or 5 x 10^n steps) for the vertical axis.
export function dailyScale({ min, max }, { count = 5, integer = false } = {}) {
    if (!(max > min)) {
        if (min < 0) return dailyScale({ min, max: 0 }, { count, integer });
        return dailyScale({ min: 0, max: Math.max(max, 1) }, { count, integer });
    }
    const rough = (max - min) / count;
    const magnitude = 10 ** Math.floor(Math.log10(rough));
    const nice = [1, 2, 5, 10].map((m) => m * magnitude).find((s) => s >= rough);
    const step = integer ? Math.max(1, nice) : nice;
    const lo = Math.floor(min / step) * step;
    const hi = Math.ceil(max / step) * step;
    const ticks = [];
    for (let i = 0; lo + i * step <= hi + step / 2; i++) {
        ticks.push(Number((lo + i * step).toPrecision(12)));
    }
    return { min: lo, max: hi, ticks };
}

export function dailyY(value, { min, max }) {
    const range = max - min;
    return range ? 7 + (max - value) / range * 86 : 93;
}

export function dailyLine(values, domain = dailyDomain([values])) {
    const y = (value) => dailyY(value, domain);
    const points = values.map((value, i) => Number.isFinite(value) ? { x: 50 + i * 100, y: y(value) } : null);
    let path = "";
    let connected = false;
    for (const point of points) {
        if (point === null) {
            connected = false;
        } else {
            path += `${connected ? "L" : "M"}${point.x},${point.y} `;
            connected = true;
        }
    }
    return { zero: y(0), points, path: path.trim() };
}

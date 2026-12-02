import { check, sleep } from "k6";
import exec from "k6/execution";
import { Counter, Rate } from "k6/metrics";

export const baseURL = (__ENV.BASE_URL || "http://api:8080").replace(/\/+$/, "");
export const buyerPassword = __ENV.BUYER_PASSWORD;
export const catalogPageSize = 12;
export const pauseSeconds = 1;
const profile = JSON.parse(open(__ENV.PROFILE_FILE));
export const errorPercent = profile.errorPercent ?? 0;
const catalogProducts = Number(__ENV.CATALOG_PRODUCTS);
if (!Number.isSafeInteger(catalogProducts) || catalogProducts < 3) {
    throw new Error("CATALOG_PRODUCTS must allow a route with three products.");
}
const catalogPages = 1 + Math.floor((catalogProducts - 3) / catalogPageSize);
const catalogStride = pageStride(catalogPages);

function pageStride(pages) {
    // A stride coprime with the page count visits every page before repeating.
    // Starting near a quarter spreads small pools across the catalog too.
    let stride = Math.max(1, Math.floor(pages / 4));
    for (;;) {
        let a = pages;
        let b = stride;
        while (b !== 0) {
            [a, b] = [b, a % b];
        }
        if (a === 1) {
            return stride;
        }
        stride++;
    }
}

const completedJourneys = new Counter("buyer_journeys_completed");
const failedJourneys = new Rate("buyer_journey_failed");
let needsRecovery = false;

export const options = {
    scenarios: {
        buyer_ramp: {
            executor: "ramping-vus",
            startVUs: profile.stages[0].target,
            stages: profile.stages.map(({ seconds, target }) => ({ duration: seconds + "s", target })),
            gracefulRampDown: "20s",
            gracefulStop: "20s",
        },
    },
    summaryTrendStats: ["min", "avg", "p(50)", "p(75)", "p(90)", "p(95)", "p(99)", "max"],
    thresholds: profile.minCompleted > 0 ? {
        checks: ["rate==1"],
        http_req_failed: ["rate==0"],
        buyer_journeys_completed: ["count>=" + profile.minCompleted],
    } : {},
};

export function setup() {
    if (!buyerPassword) {
        throw new Error("Set BUYER_PASSWORD.");
    }
}

function logStages(startTime) {
    let phaseStart = startTime;
    const phases = profile.stages.map(({ name, seconds, target }) => {
        const phaseEnd = phaseStart + seconds * 1000;
        const phase = {
            name,
            start: new Date(phaseStart).toISOString(),
            end: new Date(phaseEnd).toISOString(),
            target,
        };
        phaseStart = phaseEnd;
        return phase;
    });
    console.log(JSON.stringify({ profile: profile.name, phases }));
}

class JourneyError extends Error {}

export function requireCheck(name, passed, detail = "") {
    if (!check(passed, { [name]: (value) => value })) {
        throw new JourneyError(detail ? name + " (" + detail + ")" : name);
    }
}

export function runBuyer(buy) {
    if (exec.scenario.iterationInTest === 0) {
        logStages(exec.scenario.startTime);
    }
    const index = exec.vu.idInTest;
    const buyer = { email: `p${index}@lab4.test`, catalogPage: 1 + ((index - 1) * catalogStride) % catalogPages };
    try {
        buy(buyer, needsRecovery);
        needsRecovery = false;
        failedJourneys.add(false);
        completedJourneys.add(1);
    } catch (error) {
        if (!(error instanceof JourneyError)) {
            throw error;
        }
        failedJourneys.add(true);
        needsRecovery = true;
        console.warn(error.message);
    }
    sleep(pauseSeconds);
}

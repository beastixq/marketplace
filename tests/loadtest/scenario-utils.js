import { check } from "k6";

export class ScenarioError extends Error {}

export function requireCheck(name, passed, detail = "") {
    if (!check(passed, { [name]: (value) => value })) {
        throw new ScenarioError(detail ? name + " (" + detail + ")" : name);
    }
}

// A common schedule is consumed by the report, independently of the workload.
export function logStages(profile, startTime) {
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

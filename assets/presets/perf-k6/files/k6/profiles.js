export const profiles = {
  smoke: {
    vus: 1,
    duration: "10s",
  },
  load: {
    stages: [
      { duration: "1m", target: 20 },
      { duration: "3m", target: 20 },
      { duration: "1m", target: 0 },
    ],
  },
  stress: {
    stages: [
      { duration: "2m", target: 50 },
      { duration: "3m", target: 100 },
      { duration: "1m", target: 0 },
    ],
  },
  spike: {
    stages: [
      { duration: "30s", target: 10 },
      { duration: "1m", target: 150 },
      { duration: "30s", target: 0 },
    ],
  },
  soak: {
    stages: [
      { duration: "2m", target: 25 },
      { duration: "30m", target: 25 },
      { duration: "2m", target: 0 },
    ],
  },
};

export function selectProfile(name = "smoke") {
  const key = (name || "smoke").toLowerCase();
  const profile = profiles[key];
  if (!profile) {
    throw new Error(`Unknown k6 PROFILE "${name}". Expected one of: ${Object.keys(profiles).join(", ")}`);
  }
  return profile;
}

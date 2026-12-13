// Stateless E2E test data factories: unique per-test records prevent collisions
// across parallel Playwright workers.

let seq = 0;

export function nextId(prefix: string): string {
  seq += 1;
  return `${prefix}-${seq}-${Date.now().toString(36)}`;
}

export interface UserFixture {
  readonly id: string;
  readonly email: string;
  readonly role: "member" | "admin";
}

export function buildUser(overrides: Partial<UserFixture> = {}): UserFixture {
  const id = overrides.id ?? nextId("e2e-user");
  return {
    id,
    email: overrides.email ?? `${id}@example.test`,
    role: overrides.role ?? "member",
  };
}

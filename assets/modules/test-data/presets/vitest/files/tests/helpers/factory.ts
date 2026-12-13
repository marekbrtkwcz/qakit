// Stateless test data factories: every test receives a fresh, isolated object
// with unique defaults so parallel runs never share mutable state.

let seq = 0;

export function nextId(prefix: string): string {
  seq += 1;
  return `${prefix}-${seq}`;
}

export interface UserFixture {
  readonly id: string;
  readonly email: string;
  readonly role: "member" | "admin";
  readonly createdAt: string;
}

export function buildUser(overrides: Partial<UserFixture> = {}): UserFixture {
  const id = overrides.id ?? nextId("user");
  return {
    id,
    email: overrides.email ?? `${id}@example.test`,
    role: overrides.role ?? "member",
    createdAt: overrides.createdAt ?? "2026-01-01T12:00:00.000Z",
  };
}

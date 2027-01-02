// The signed-in person, as GET /auth/session answers it
// (cmd/semteams/signin/service.go).

export type Role = "read" | "write" | "admin";

export interface SessionAnswer {
  /** "off" means that sign-in is switched off and everyone is one local person. */
  sign_in: "on" | "off";
  person: { id: string; name: string };
  /** The role on everything, runs and the graph included. Absent: none. */
  all_programs?: Role;
  /** The role on each named program. */
  programs: Record<string, Role>;
}

const RANK: Record<Role, number> = { read: 1, write: 2, admin: 3 };

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isRole(value: unknown): value is Role {
  return typeof value === "string" && Object.hasOwn(RANK, value);
}

/** Checks the answer's shape; null for anything that is not a whole answer. */
export function parseSessionAnswer(value: unknown): SessionAnswer | null {
  if (!isObject(value) || !isObject(value.person) || !isObject(value.programs)) return null;
  const { sign_in, person, all_programs, programs } = value;
  if (sign_in !== "on" && sign_in !== "off") return null;
  if (typeof person.id !== "string" || typeof person.name !== "string") return null;
  if (all_programs !== undefined && !isRole(all_programs)) return null;
  if (!Object.values(programs).every(isRole)) return null;
  return value as unknown as SessionAnswer;
}

/** Whether `role` is `need` or a higher one. No role includes none. */
export function includesRole(role: Role | undefined, need: Role): boolean {
  return role !== undefined && RANK[role] >= RANK[need]; // false for anything that is no role
}

/** Whether the person may read one program. */
export function mayReadProgram(session: SessionAnswer, programId: string): boolean {
  return (
    includesRole(session.all_programs, "read") || includesRole(session.programs[programId], "read")
  );
}

import { describe, expect, it } from "vitest";
import { invitationInputProblem, invitationTokenFromInput } from "./auth-form";

const token = "YcZ9X_f6gJqKzUuW8z2J0q5I0d4TtA5T-KHnZPZr6xU";

describe("optional registration invitation", () => {
  it("accepts the real generated fragment link and existing query links", () => {
    for (const value of [token, ` /invite#token=${token} `, `https://studio.example/invite#token=${token}`, `https://studio.example/?invite=${token}`, `/?token=${token}`, `#token=${token}`]) {
      expect(invitationTokenFromInput(value)).toBe(token);
    }
  });

  it("only treats an actually empty input as invitation-free registration", () => {
    expect(invitationTokenFromInput("  ")).toBe("");
    expect(invitationInputProblem("")).toBe("");
    for (const input of ["123456", "/invite#token=", "https://studio.example/?invite="]) {
      expect(invitationTokenFromInput(input)).not.toBe("");
    }
    expect(invitationInputProblem("123456")).toContain("清空");
  });

  it("rejects incomplete or oversized token values without replacing them with a blank", () => {
    expect(invitationInputProblem(token)).toBe("");
    for (const value of ["x".repeat(31), "x".repeat(101), `${token} extra`, `${token}#suffix`]) {
      expect(invitationInputProblem(value)).not.toBe("");
    }
  });
});

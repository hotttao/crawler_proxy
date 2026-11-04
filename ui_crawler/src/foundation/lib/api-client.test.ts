import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { ApiError, getCurrentUser, request } from "./api-client";

afterEach(() => vi.unstubAllGlobals());
describe("external API boundary", () => {
  it("rejects unauthorized calls without consuming or echoing the response body", async () => {
    const json = vi.fn();
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: false, status: 401, json }),
    );
    await expect(getCurrentUser()).rejects.toEqual(new ApiError(401));
    expect(json).not.toHaveBeenCalled();
  });
  it("validates returned identity before entering internal state", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => ({ username: "missing-id" }),
      }),
    );
    await expect(getCurrentUser()).rejects.toBeInstanceOf(z.ZodError);
  });
  it("uses same-origin credentials, without a browser token or client-selected owner", async () => {
    const fetcher = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ id: "verified-owner", username: "Personal" }),
    });
    vi.stubGlobal("fetch", fetcher);
    await expect(getCurrentUser()).resolves.toEqual({
      id: "verified-owner",
      username: "Personal",
    });
    expect(fetcher).toHaveBeenCalledWith(
      "/api/auth/me",
      expect.objectContaining({
        credentials: "include",
        headers: { "Content-Type": "application/json" },
      }),
    );
  });
  it("does not turn missing job APIs into empty successful results", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: false, status: 404 }),
    );
    await expect(
      request(
        "/crawler-api/v1/jobs",
        z.object({ items: z.array(z.unknown()) }),
      ),
    ).rejects.toEqual(new ApiError(404));
  });
});

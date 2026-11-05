import { z } from "zod";

export class ApiError extends Error {
  readonly status: number;
  constructor(status: number) {
    super(`HTTP ${status}`);
    this.status = status;
  }
}

// Validate each external response here once; callers receive typed values.
export async function request<T>(
  path: string,
  schema: z.ZodType<T, z.ZodTypeDef, unknown>,
  options?: RequestInit,
): Promise<T> {
  const response = await fetch(path, {
    ...options,
    credentials: "include",
    headers: { "Content-Type": "application/json", ...options?.headers },
  });
  if (!response.ok) throw new ApiError(response.status);
  return schema.parse(await response.json());
}

const userSchema = z.object({
  id: z.string().min(1),
  username: z.string().optional(),
});
export type User = z.infer<typeof userSchema>;
export const getCurrentUser = () => request("/api/auth/me", userSchema);

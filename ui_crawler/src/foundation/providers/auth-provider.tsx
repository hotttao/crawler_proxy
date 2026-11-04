import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";
import { getCurrentUser, type User } from "@/foundation/lib/api-client";

interface AuthState {
  user: User | null;
  loading: boolean;
  error: unknown;
  retry: () => void;
}
const AuthContext = createContext<AuthState | null>(null);

// Same identity endpoint as ui_workflow. Local proxy supplies the .env token.
export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState({
    user: null as User | null,
    loading: true,
    error: null as unknown,
  });
  const [attempt, setAttempt] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt explicitly retries the network request.
  useEffect(() => {
    let active = true;
    setState({ user: null, loading: true, error: null });
    getCurrentUser().then(
      (user) => {
        if (active) setState({ user, loading: false, error: null });
      },
      (error) => {
        if (active) setState({ user: null, loading: false, error });
      },
    );
    return () => {
      active = false;
    };
  }, [attempt]);
  return (
    <AuthContext.Provider
      value={{ ...state, retry: () => setAttempt((value) => value + 1) }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error("AuthProvider is required");
  return value;
}

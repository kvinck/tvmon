import axios from "axios";

const apiClient = axios.create({ baseURL: "/api" });

export default apiClient;

/** Returns the server's {"error": ...} message when present. */
export function getApiErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<{ error?: string }>(error)) {
    return error.response?.data?.error ?? error.message;
  }
  return fallback;
}

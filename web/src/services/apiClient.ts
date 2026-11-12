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

/** Like getApiErrorMessage, for requests made with responseType "blob". */
export async function getBlobErrorMessage(error: unknown, fallback: string): Promise<string> {
  if (axios.isAxiosError(error) && error.response?.data instanceof Blob) {
    try {
      const body: unknown = JSON.parse(await error.response.data.text());
      if (typeof body === "object" && body !== null && "error" in body && typeof body.error === "string") {
        return body.error;
      }
    } catch {
      // Not a JSON error body; fall through to the status message.
    }
    return error.message;
  }
  return getApiErrorMessage(error, fallback);
}

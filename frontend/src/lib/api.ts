// Base URL of the backend API. Configure per-environment via VITE_API_BASE_URL
// (see frontend/.env.example); falls back to localhost for local dev.
export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL ?? "http://localhost:8080";

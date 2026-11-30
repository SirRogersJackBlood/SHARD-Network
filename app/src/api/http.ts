// Live client for the operator API (docs/operator-api.md). Used once config.json sets "api".
import type { Api } from "./types.ts";

export function httpApi(base: string): Api {
  const root = base.replace(/\/+$/, "");
  const get = async <T,>(path: string): Promise<T> => {
    const r = await fetch(`${root}${path}`, { headers: { accept: "application/json" } });
    if (!r.ok) throw new Error(`${r.status} ${r.statusText} for ${path}`);
    return r.json() as Promise<T>;
  };
  const id = (s: string) => encodeURIComponent(s);
  return {
    network: () => get("/v1/network"),
    operatorNodes: (address) => get(`/v1/operators/${id(address)}/nodes`),
    node: (nodeId) => get(`/v1/nodes/${id(nodeId)}`),
    stake: (nodeId) => get(`/v1/nodes/${id(nodeId)}/stake`),
    rewards: (nodeId, epochs) => get(`/v1/nodes/${id(nodeId)}/rewards?epochs=${epochs}`),
    events: (nodeId, limit) => get(`/v1/nodes/${id(nodeId)}/events?limit=${limit}`),
  };
}

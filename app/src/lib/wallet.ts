// Minimal EIP-1193 wallet connection. The console only reads the address: it never asks the
// wallet to sign anything until the testnet's bonding contracts exist.

interface Eip1193 {
  request(args: { method: string; params?: unknown[] }): Promise<unknown>;
  on?(event: string, handler: (...args: unknown[]) => void): void;
  removeListener?(event: string, handler: (...args: unknown[]) => void): void;
}

declare global {
  interface Window { ethereum?: Eip1193 }
}

export const hasWallet = () => typeof window !== "undefined" && !!window.ethereum;

export async function connectWallet(): Promise<string | null> {
  if (!window.ethereum) return null;
  const accounts = (await window.ethereum.request({ method: "eth_requestAccounts" })) as string[];
  return accounts[0] ?? null;
}

export function onAccountsChanged(cb: (address: string | null) => void): () => void {
  const eth = window.ethereum;
  if (!eth?.on) return () => {};
  const handler = (...args: unknown[]) => cb(((args[0] as string[]) ?? [])[0] ?? null);
  eth.on("accountsChanged", handler);
  return () => eth.removeListener?.("accountsChanged", handler);
}

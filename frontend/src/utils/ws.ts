/** Subprotocol marker the backend echoes back to accept the handshake. */
export const WS_TOKEN_SUBPROTOCOL = 'starbyte.v1';

/** Browsers cannot set Authorization on a WebSocket, so the access token rides
 * as a subprotocol value instead of the URL (which leaks into access logs). */
export function buildWSProtocols(token: string): string[] {
  return [WS_TOKEN_SUBPROTOCOL, token];
}

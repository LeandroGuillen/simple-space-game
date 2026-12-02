import { A } from "@solidjs/router";
import { For, Show } from "solid-js";

import { canDeclareWar, canOfferPeace, diplomacyStatusTooltip, formatRelation, type DiplomacyContactRow } from "../lib/diplomacy";
import type { PeaceOrderKind } from "../lib/types/commands";
import { formatStardate } from "../lib/utils";

type DiplomacyContactsProps = {
  rows: DiplomacyContactRow[];
  /** Empires with a declaration of war queued for this turn. */
  queuedWarIds?: readonly number[];
  onDeclareWar?: (playerId: number) => void;
  onCancelDeclareWar?: (playerId: number) => void;
  /** The peace order queued this turn for an empire, if any. */
  queuedPeace?: (playerId: number) => PeaceOrderKind | null;
  onPeaceOrder?: (kind: PeaceOrderKind, playerId: number) => void;
  onCancelPeaceOrder?: (playerId: number) => void;
};

const QUEUED_PEACE_LABEL: Record<PeaceOrderKind, string> = {
  offerPeace: "Peace offer queued",
  acceptPeace: "Acceptance queued",
  rejectPeace: "Rejection queued",
};

/**
 * Contacted empires with their status, relation and its modifiers. Declare
 * War, Offer Peace and Accept / Reject (an incoming peace offer) queue turn
 * orders that resolve with the next turn.
 */
export function DiplomacyContacts(props: DiplomacyContactsProps) {
  const queued = () => props.queuedWarIds ?? [];
  const isQueued = (row: DiplomacyContactRow) => queued().includes(row.playerId);
  const peaceQueued = (row: DiplomacyContactRow) => props.queuedPeace?.(row.playerId) ?? null;
  const peaceQueuedIds = () => props.rows.filter((row) => peaceQueued(row) !== null).map((row) => row.playerId);
  return (
    <Show
      when={props.rows.length > 0}
      fallback={<p class="empty-copy">You have not met any other empire yet. Send fleets out to explore.</p>}
    >
      <div class="table-frame">
        <table class="data-table" aria-label="Contacts">
          <thead>
            <tr>
              <th>Empire</th>
              <th>Race</th>
              <th>Government</th>
              <th>Status</th>
              <th>Relation</th>
              <th>Relation modifiers</th>
              <th>First contact</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            <For each={props.rows}>
              {(row) => (
                <tr data-player-id={row.playerId}>
                  <td>
                    <span class="diplomacy-swatch" style={{ background: row.color }} aria-hidden="true" />
                    {row.name}
                  </td>
                  <td>{row.raceName}</td>
                  <td>{row.government}</td>
                  <td class={row.atWar ? "diplomacy-status-war" : undefined} title={diplomacyStatusTooltip(row.status)}>
                    {row.status}
                  </td>
                  <td>{row.relation}</td>
                  <td>
                    <ul class="relation-breakdown" aria-label={`Relation modifiers with ${row.name}`}>
                      <For each={row.relationBreakdown}>
                        {(modifier) => (
                          <li>
                            {modifier.label} {formatRelation(modifier.value)}
                          </li>
                        )}
                      </For>
                    </ul>
                  </td>
                  <td>
                    <Show when={row.starId} fallback={formatStardate(row.metTurn)}>
                      <A href={`/galaxy?star=${row.starId}`}>{row.starName || `Star ${row.starId}`}</A>
                      {` · ${formatStardate(row.metTurn)}`}
                    </Show>
                  </td>
                  <td>
                    <button
                      type="button"
                      class="secondary-button"
                      disabled={!canDeclareWar(row, queued()) || !props.onDeclareWar}
                      title={
                        row.eliminated
                          ? "This empire has been eliminated"
                          : row.atWar
                            ? "Already at war"
                            : isQueued(row)
                              ? "War will be declared when the turn ends"
                              : "Declare war when the turn ends"
                      }
                      onClick={() => props.onDeclareWar?.(row.playerId)}
                    >
                      {isQueued(row) ? "War queued" : "Declare War"}
                    </button>
                    <Show when={isQueued(row) && props.onCancelDeclareWar}>
                      {" "}
                      <button type="button" class="secondary-button" onClick={() => props.onCancelDeclareWar?.(row.playerId)}>
                        Cancel
                      </button>
                    </Show>{" "}
                    <Show
                      when={row.peaceOfferReceived}
                      fallback={
                        <button
                          type="button"
                          class="secondary-button"
                          disabled={!canOfferPeace(row, peaceQueuedIds()) || !props.onPeaceOrder}
                          title={
                            row.eliminated
                              ? "This empire has been eliminated"
                              : !row.atWar
                                ? "You can only offer peace to an empire you are at war with"
                                : row.peaceOfferSent
                                  ? "Your peace offer is waiting for their answer"
                                  : peaceQueued(row)
                                    ? "Peace will be offered when the turn ends"
                                    : "Offer peace when the turn ends"
                          }
                          onClick={() => props.onPeaceOrder?.("offerPeace", row.playerId)}
                        >
                          {peaceQueued(row) === "offerPeace" ? QUEUED_PEACE_LABEL.offerPeace : row.peaceOfferSent ? "Peace offered" : "Offer Peace"}
                        </button>
                      }
                    >
                      <span class="diplomacy-offer">Offers peace:</span>{" "}
                      <button
                        type="button"
                        class="secondary-button"
                        disabled={peaceQueued(row) !== null || !props.onPeaceOrder}
                        onClick={() => props.onPeaceOrder?.("acceptPeace", row.playerId)}
                      >
                        {peaceQueued(row) === "acceptPeace" ? QUEUED_PEACE_LABEL.acceptPeace : "Accept"}
                      </button>{" "}
                      <button
                        type="button"
                        class="secondary-button"
                        disabled={peaceQueued(row) !== null || !props.onPeaceOrder}
                        onClick={() => props.onPeaceOrder?.("rejectPeace", row.playerId)}
                      >
                        {peaceQueued(row) === "rejectPeace" ? QUEUED_PEACE_LABEL.rejectPeace : "Reject"}
                      </button>
                    </Show>
                    <Show when={peaceQueued(row) && props.onCancelPeaceOrder}>
                      {" "}
                      <button type="button" class="secondary-button" onClick={() => props.onCancelPeaceOrder?.(row.playerId)}>
                        Cancel peace order
                      </button>
                    </Show>
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
      </div>
    </Show>
  );
}

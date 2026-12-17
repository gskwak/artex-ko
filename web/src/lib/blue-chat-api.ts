import { api } from "@/lib/api";
import { blueRequest } from "@/lib/blue-api";
import type { Activity, Agent, ChatAttachment, Conversation } from "@/lib/types";

// Blue team chat API. It mirrors the red team chat calls in lib/api.ts, but every
// route lives under /api/blue, where the server accepts only blue team agents and
// their conversations. The two chats therefore never see each other's threads.

type MessagesPage = { items: Activity[]; cursor: number; running: boolean; hasMore: boolean };

function list<T>(value: T[] | null | undefined): T[] {
  return Array.isArray(value) ? value : [];
}

function page(value: Partial<MessagesPage>): MessagesPage {
  return {
    items: list(value.items),
    cursor: value.cursor ?? 0,
    running: !!value.running,
    hasMore: !!value.hasMore,
  };
}

function json(method: "POST" | "PATCH", body: unknown): RequestInit {
  return { method, body: JSON.stringify(body) };
}

export const blueChatApi = {
  agents: () => blueRequest<{ agents: Agent[] }>("/agents").then((r) => list(r.agents)),
  conversations: () =>
    blueRequest<{ conversations: Conversation[] }>("/conversations").then((r) => list(r.conversations)),
  createConversation: (agent_key: string, title = "", llm_profile_id?: number | null) =>
    blueRequest<Conversation>(
      "/conversations",
      json("POST", { agent_key, title, llm_profile_id: llm_profile_id ?? null }),
    ),
  renameConversation: (id: number, title: string) =>
    blueRequest<Conversation>(`/conversations/${id}`, json("PATCH", { title })),
  pinConversation: (id: number, pinned: boolean) =>
    blueRequest<Conversation>(`/conversations/${id}`, json("PATCH", { pinned })),
  updateConversationProfile: (id: number, llm_profile_id: number | null) =>
    blueRequest<{ ok: boolean }>(`/conversations/${id}/profile`, json("PATCH", { llm_profile_id })),
  deleteConversation: (id: number) => blueRequest<{ deleted: number }>(`/conversations/${id}`, { method: "DELETE" }),
  deleteConversations: (ids: number[]) =>
    blueRequest<{ items: { id: number; ok: boolean; error?: string }[] }>(
      "/conversations/delete/batch",
      json("POST", { ids }),
    ),
  conversationMessages: (id: number, since = 0) =>
    blueRequest<Partial<MessagesPage>>(`/conversations/${id}/messages?since=${since}`).then(page),
  conversationHistory: (id: number, before = 0, limit = 200) => {
    const q = new URLSearchParams({ limit: String(limit) });
    if (before > 0) q.set("before", String(before));
    return blueRequest<Partial<MessagesPage>>(`/conversations/${id}/messages?${q.toString()}`).then(page);
  },
  conversationMsgDetail: (id: number, seq: number) =>
    blueRequest<{ detail: string }>(`/conversations/${id}/messages/${seq}`).then((r) => r.detail ?? ""),
  sendConversationMessage: (id: number, message: string, attachments?: ChatAttachment[]) =>
    blueRequest<{ status: string }>(`/conversations/${id}/messages`, json("POST", { message, attachments })),
  stopConversation: (id: number) => blueRequest<{ status: string }>(`/conversations/${id}/stop`, json("POST", {})),
  // Uploads land in the conversation's own session folder (sessions/conv-<id>/),
  // which is per conversation, so the shared upload endpoint keeps them apart.
  chatUpload: (id: number, files: File[]) => api.chatUpload("session", `conv-${id}`, files),
  // Side questions for a blue conversation use the blue route prefix.
  sideQuestionBase: (id: number) => `/api/blue/conversations/${id}`,
};

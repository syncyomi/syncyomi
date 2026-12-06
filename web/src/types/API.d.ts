interface APIKey {
  name: string;
  key: string;
  scopes: string[];
  created_at: Date;
}

interface SyncStatus {
  last_synced_at: string | null;
  last_event_at: string | null;
  last_event: string;
  last_status: "" | "running" | "success" | "error" | "cancelled";
  last_device: string;
  last_message: string;
  // fields below are absent on servers predating them; render fallbacks
  last_protocol?: "" | "v1" | "v2";
  data_size: number;
  data_updated_at: string | null;
  seq?: number;
  manga_count?: number;
  chapter_count?: number;
  category_count?: number;
  history_limit?: number;
  payload_due_at?: string | null;
  payload_interval_seconds?: number;
  syncing?: number;
}

interface SyncDevice {
  id: number;
  device_id: string;
  device_name: string;
  display_name: string;
  app_name: string;
  app_version: string;
  last_seen: string;
  last_event: string;
  last_status: string;
  last_message: string;
  protocol: "" | "v1" | "v2";
  cursor: number;
  created_at: string;
}

interface SyncHistoryEntry {
  id: number;
  etag: string;
  size: number;
  created_at: string;
}

interface SyncChanges {
  manga_added: number;
  manga_changed: number;
  manga_removed: number;
  chapters_added: number;
  chapters_changed: number;
  chapters_removed: number;
  chapters_read: number;
  categories_added: number;
  categories_changed: number;
  categories_removed: number;
  categories_renamed: number;
  history_changed: number;
  other_changed: number;
}

interface SyncLogEntry {
  id: number;
  device_id: string;
  device_name: string;
  protocol: "" | "v1" | "v2";
  kind: "full" | "delta";
  status: "success" | "failed" | "error" | "cancelled" | "unreported";
  message: string;
  started_at: string;
  finished_at: string;
  duration_ms: number;
  uploaded_items: number;
  sent_items: number;
  bytes_received: number;
  changes: SyncChanges;
}

interface SyncLogPage {
  entries: SyncLogEntry[];
  next_before: number | null;
}

type SyncLogFilter = "all" | "changes" | "failed";

type SyncStage = "waiting" | "receiving" | "merging" | "sending";

interface SyncProgress {
  device_id: string;
  device_name: string;
  kind: "full" | "delta";
  stage: SyncStage;
  parts: { done: number; total: number } | null;
  bytes: { received: number; expected: number };
  bytes_received: number;
  uploaded_items: number;
  sent_items: number;
  started_at: string;
  last_activity_at: string;
}

interface SyncProgressList {
  syncs: SyncProgress[];
}

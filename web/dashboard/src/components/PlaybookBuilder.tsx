"use client";

import { useState, useCallback } from "react";
import type { Playbook, PlaybookAction, PlaybookTrigger } from "@/lib/api";

const ACTION_TYPES = [
  { value: "scale_workers", label: "Scale Workers", icon: "⚡" },
  { value: "pause_queue", label: "Pause Queue", icon: "⏸️" },
  { value: "resume_queue", label: "Resume Queue", icon: "▶️" },
  { value: "notify_slack", label: "Notify Slack", icon: "💬" },
  { value: "notify_pagerduty", label: "Notify PagerDuty", icon: "📟" },
  { value: "run_diagnostics", label: "Run Diagnostics", icon: "🔍" },
  { value: "wait_for_approval", label: "Wait for Approval", icon: "✋" },
  { value: "rollback", label: "Rollback", icon: "↩️" },
];

const SEVERITY_OPTIONS = ["sev1", "sev2", "sev3", "sev4", "sev5"];

const INCIDENT_TYPES = [
  "backlog_spike",
  "retry_storm",
  "stalled_queue",
  "worker_drift",
  "dead_letter_growth",
  "heartbeat_timeout",
];

interface Props {
  onSave: (playbook: Partial<Playbook>) => void;
  onCancel: () => void;
  isSaving: boolean;
}

export default function PlaybookBuilder({ onSave, onCancel, isSaving }: Props) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [trigger, setTrigger] = useState<PlaybookTrigger>({
    incident_type: "",
    severity: [],
    queue_pattern: "",
  });
  const [actions, setActions] = useState<PlaybookAction[]>([]);
  const [approvalRequired, setApprovalRequired] = useState(false);
  const [draggedIndex, setDraggedIndex] = useState<number | null>(null);

  const addAction = useCallback((type: string) => {
    setActions((prev) => [...prev, { type, target: "", parameters: {} }]);
  }, []);

  const removeAction = useCallback((index: number) => {
    setActions((prev) => prev.filter((_, i) => i !== index));
  }, []);

  const updateAction = useCallback(
    (index: number, field: string, value: string) => {
      setActions((prev) =>
        prev.map((a, i) => (i === index ? { ...a, [field]: value } : a))
      );
    },
    []
  );

  const handleDragStart = (index: number) => setDraggedIndex(index);

  const handleDrop = (dropIndex: number) => {
    if (draggedIndex === null || draggedIndex === dropIndex) return;
    setActions((prev) => {
      const newActions = [...prev];
      const [moved] = newActions.splice(draggedIndex, 1);
      newActions.splice(dropIndex, 0, moved);
      return newActions;
    });
    setDraggedIndex(null);
  };

  const toggleSeverity = (sev: string) => {
    setTrigger((prev) => ({
      ...prev,
      severity: prev.severity?.includes(sev)
        ? prev.severity.filter((s) => s !== sev)
        : [...(prev.severity || []), sev],
    }));
  };

  const handleSave = () => {
    if (!name.trim()) return;
    onSave({
      name: name.trim(),
      description: description.trim() || undefined,
      enabled: true,
      trigger,
      actions,
      approval_required: approvalRequired,
    });
  };

  const generatePreviewYaml = () => {
    return JSON.stringify(
      {
        name,
        description: description || undefined,
        trigger,
        actions,
        approval_required: approvalRequired,
      },
      null,
      2
    );
  };

  return (
    <div className="space-y-6">
      {/* Basic Info */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label className="block text-sm font-medium text-slate-300 mb-1">
            Playbook Name *
          </label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full bg-slate-900 text-slate-200 px-3 py-2 rounded-lg border border-slate-600 focus:border-cyan-500 focus:outline-none text-sm"
            placeholder="e.g., Scale on backlog spike"
          />
        </div>
        <div>
          <label className="block text-sm font-medium text-slate-300 mb-1">
            Description
          </label>
          <input
            type="text"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            className="w-full bg-slate-900 text-slate-200 px-3 py-2 rounded-lg border border-slate-600 focus:border-cyan-500 focus:outline-none text-sm"
            placeholder="Brief description of what this playbook does"
          />
        </div>
      </div>

      {/* Trigger Configuration */}
      <div className="bg-slate-900/50 rounded-lg border border-slate-700 p-4">
        <h3 className="text-sm font-semibold text-slate-200 mb-3 flex items-center gap-2">
          <span className="w-6 h-6 bg-amber-600 rounded-full flex items-center justify-center text-xs">
            T
          </span>
          Trigger Condition
        </h3>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <label className="block text-xs text-slate-400 mb-1">Incident Type</label>
            <select
              value={trigger.incident_type || ""}
              onChange={(e) =>
                setTrigger((prev) => ({ ...prev, incident_type: e.target.value }))
              }
              className="w-full bg-slate-800 text-slate-200 px-3 py-2 rounded-lg border border-slate-600 text-sm"
            >
              <option value="">Any type</option>
              {INCIDENT_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t.replace(/_/g, " ")}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="block text-xs text-slate-400 mb-1">Severity Filter</label>
            <div className="flex gap-1 flex-wrap">
              {SEVERITY_OPTIONS.map((sev) => (
                <button
                  key={sev}
                  onClick={() => toggleSeverity(sev)}
                  className={`px-2 py-1 text-xs rounded ${
                    trigger.severity?.includes(sev)
                      ? "bg-cyan-600 text-white"
                      : "bg-slate-700 text-slate-400"
                  }`}
                >
                  {sev}
                </button>
              ))}
            </div>
          </div>
          <div>
            <label className="block text-xs text-slate-400 mb-1">Queue Pattern</label>
            <input
              type="text"
              value={trigger.queue_pattern || ""}
              onChange={(e) =>
                setTrigger((prev) => ({ ...prev, queue_pattern: e.target.value }))
              }
              className="w-full bg-slate-800 text-slate-200 px-3 py-2 rounded-lg border border-slate-600 text-sm"
              placeholder="e.g., *:default:*"
            />
          </div>
        </div>
      </div>

      {/* Action Pipeline */}
      <div className="bg-slate-900/50 rounded-lg border border-slate-700 p-4">
        <h3 className="text-sm font-semibold text-slate-200 mb-3 flex items-center gap-2">
          <span className="w-6 h-6 bg-cyan-600 rounded-full flex items-center justify-center text-xs">
            A
          </span>
          Action Pipeline
        </h3>

        {/* Available actions to add */}
        <div className="flex flex-wrap gap-2 mb-4">
          {ACTION_TYPES.map(({ value, label, icon }) => (
            <button
              key={value}
              onClick={() => addAction(value)}
              className="flex items-center gap-1 px-3 py-1.5 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded-lg text-xs border border-slate-600 transition-colors"
            >
              <span>{icon}</span> {label}
            </button>
          ))}
        </div>

        {/* Action list */}
        {actions.length === 0 ? (
          <div className="text-center py-8 text-slate-500 text-sm">
            Click an action above to add it to the pipeline
          </div>
        ) : (
          <div className="space-y-2">
            {actions.map((action, index) => {
              const actionDef = ACTION_TYPES.find((a) => a.value === action.type);
              return (
                <div
                  key={index}
                  draggable
                  onDragStart={() => handleDragStart(index)}
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={() => handleDrop(index)}
                  className="flex items-center gap-3 bg-slate-800 rounded-lg p-3 border border-slate-600 cursor-move hover:border-slate-500 transition-colors"
                >
                  <span className="text-slate-500 text-xs font-mono w-6">
                    {index + 1}.
                  </span>
                  <span className="text-lg">{actionDef?.icon ?? "⚙️"}</span>
                  <span className="text-sm text-slate-200 font-medium w-36">
                    {actionDef?.label ?? action.type}
                  </span>
                  <input
                    type="text"
                    value={action.target || ""}
                    onChange={(e) => updateAction(index, "target", e.target.value)}
                    className="flex-1 bg-slate-900 text-slate-200 px-2 py-1 rounded border border-slate-600 text-xs"
                    placeholder="Target (queue/pool ID)"
                  />
                  <button
                    onClick={() => removeAction(index)}
                    className="text-red-400 hover:text-red-300 text-sm"
                  >
                    ✕
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Options */}
      <div className="flex items-center gap-4">
        <label className="flex items-center gap-2 text-sm text-slate-300">
          <input
            type="checkbox"
            checked={approvalRequired}
            onChange={(e) => setApprovalRequired(e.target.checked)}
            className="rounded border-slate-600"
          />
          Require approval before execution
        </label>
      </div>

      {/* Preview */}
      <details className="bg-slate-900/50 rounded-lg border border-slate-700">
        <summary className="px-4 py-2 text-sm text-slate-400 cursor-pointer hover:text-slate-200">
          Preview Configuration (JSON)
        </summary>
        <pre className="px-4 pb-4 text-xs text-slate-400 font-mono overflow-x-auto">
          {generatePreviewYaml()}
        </pre>
      </details>

      {/* Actions */}
      <div className="flex justify-end gap-2">
        <button
          onClick={onCancel}
          className="px-4 py-2 text-sm text-slate-400 hover:text-slate-200"
        >
          Cancel
        </button>
        <button
          onClick={handleSave}
          disabled={isSaving || !name.trim()}
          className="bg-cyan-600 hover:bg-cyan-500 text-white px-6 py-2 rounded-lg text-sm font-medium disabled:opacity-50 transition-colors"
        >
          {isSaving ? "Saving..." : "Create & Deploy"}
        </button>
      </div>
    </div>
  );
}

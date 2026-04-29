"use client";

import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { fetchPlaybooks, createPlaybook, deployPlaybook, type Playbook } from "@/lib/api";
import { useState } from "react";
import PlaybookBuilder from "@/components/PlaybookBuilder";
import StatusBadge from "@/components/StatusBadge";

export default function PlaybooksPage() {
  const queryClient = useQueryClient();
  const [showBuilder, setShowBuilder] = useState(false);
  const [yamlMode, setYamlMode] = useState(false);
  const [yamlText, setYamlText] = useState("");

  const { data: playbooks = [], isLoading } = useQuery({
    queryKey: ["playbooks"],
    queryFn: fetchPlaybooks,
  });

  const createMutation = useMutation({
    mutationFn: createPlaybook,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["playbooks"] });
      setShowBuilder(false);
      setYamlText("");
    },
  });

  const deployMutation = useMutation({
    mutationFn: deployPlaybook,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["playbooks"] }),
  });

  const handleSaveFromBuilder = (playbook: Partial<Playbook>) => {
    createMutation.mutate(playbook);
  };

  const handleSaveYaml = () => {
    try {
      const parsed = JSON.parse(yamlText);
      createMutation.mutate(parsed);
    } catch {
      alert("Invalid JSON/YAML format");
    }
  };

  return (
    <div>
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Playbooks</h1>
          <p className="text-slate-400 text-sm mt-1">
            Automated incident response workflows
          </p>
        </div>
        <div className="flex gap-2">
          <button
            onClick={() => { setShowBuilder(true); setYamlMode(false); }}
            className="bg-cyan-600 hover:bg-cyan-500 text-white px-4 py-2 rounded-lg text-sm font-medium transition-colors"
          >
            + Visual Builder
          </button>
          <button
            onClick={() => { setShowBuilder(true); setYamlMode(true); }}
            className="bg-slate-700 hover:bg-slate-600 text-slate-200 px-4 py-2 rounded-lg text-sm font-medium transition-colors"
          >
            YAML Editor
          </button>
        </div>
      </div>

      {showBuilder && (
        <div className="mb-6 bg-slate-800/50 rounded-xl border border-slate-700/50 p-6">
          <div className="flex items-center justify-between mb-4">
            <h2 className="text-lg font-semibold text-slate-100">
              {yamlMode ? "YAML Editor" : "Visual Playbook Builder"}
            </h2>
            <button
              onClick={() => setShowBuilder(false)}
              className="text-slate-400 hover:text-slate-200"
            >
              ✕
            </button>
          </div>

          {yamlMode ? (
            <div>
              <textarea
                value={yamlText}
                onChange={(e) => setYamlText(e.target.value)}
                className="w-full h-64 bg-slate-900 text-slate-200 font-mono text-sm p-4 rounded-lg border border-slate-600 focus:border-cyan-500 focus:outline-none"
                placeholder={`{\n  "name": "Scale on backlog spike",\n  "trigger": { "incident_type": "backlog_spike", "severity": ["sev1", "sev2"] },\n  "actions": [\n    { "type": "scale_workers", "target": "sidekiq-workers", "parameters": { "replicas": 5 } }\n  ],\n  "approval_required": true\n}`}
              />
              <div className="flex justify-end gap-2 mt-4">
                <button
                  onClick={() => setShowBuilder(false)}
                  className="px-4 py-2 text-sm text-slate-400 hover:text-slate-200"
                >
                  Cancel
                </button>
                <button
                  onClick={handleSaveYaml}
                  disabled={createMutation.isPending}
                  className="bg-cyan-600 hover:bg-cyan-500 text-white px-4 py-2 rounded-lg text-sm font-medium disabled:opacity-50"
                >
                  {createMutation.isPending ? "Saving..." : "Deploy Playbook"}
                </button>
              </div>
            </div>
          ) : (
            <PlaybookBuilder
              onSave={handleSaveFromBuilder}
              onCancel={() => setShowBuilder(false)}
              isSaving={createMutation.isPending}
            />
          )}
        </div>
      )}

      {isLoading ? (
        <div className="text-slate-400 text-center py-12">Loading playbooks...</div>
      ) : playbooks.length === 0 ? (
        <div className="text-center py-16">
          <div className="text-4xl mb-4">📋</div>
          <h3 className="text-lg font-medium text-slate-300 mb-2">No playbooks yet</h3>
          <p className="text-slate-500 text-sm">
            Create your first automated incident response playbook
          </p>
        </div>
      ) : (
        <div className="grid gap-4">
          {playbooks.map((pb: Playbook) => (
            <div
              key={pb.id}
              className="bg-slate-800/50 rounded-xl border border-slate-700/50 p-5 hover:border-slate-600/50 transition-colors"
            >
              <div className="flex items-start justify-between">
                <div>
                  <div className="flex items-center gap-3">
                    <h3 className="text-lg font-semibold text-slate-100">{pb.name}</h3>
                    <StatusBadge status={pb.enabled ? "active" : "disabled"} />
                    {pb.approval_required && (
                      <span className="text-xs px-2 py-0.5 bg-amber-900/30 text-amber-400 rounded-full">
                        Requires Approval
                      </span>
                    )}
                  </div>
                  {pb.description && (
                    <p className="text-slate-400 text-sm mt-1">{pb.description}</p>
                  )}
                  <div className="flex gap-4 mt-3 text-xs text-slate-500">
                    {pb.trigger.incident_type && (
                      <span>Trigger: <span className="text-slate-300">{pb.trigger.incident_type}</span></span>
                    )}
                    {pb.trigger.severity && (
                      <span>Severity: <span className="text-slate-300">{pb.trigger.severity.join(", ")}</span></span>
                    )}
                    <span>Actions: <span className="text-slate-300">{pb.actions?.length ?? 0}</span></span>
                  </div>
                </div>
                <button
                  onClick={() => deployMutation.mutate(pb.id)}
                  disabled={deployMutation.isPending}
                  className="bg-emerald-700 hover:bg-emerald-600 text-white px-3 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50"
                >
                  Deploy
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

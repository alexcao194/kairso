"use client";

import { use } from "react";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { CodeActivity } from "@/components/git/CodeActivity";

export default function ProjectCodePage({ params }: { params: Promise<{ projectId: string }> }) {
  const { projectId } = use(params);
  const { workspaceId } = useWorkspace();
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[980px] p-5">
        <CodeActivity workspaceId={workspaceId} projectId={projectId} />
      </div>
    </div>
  );
}

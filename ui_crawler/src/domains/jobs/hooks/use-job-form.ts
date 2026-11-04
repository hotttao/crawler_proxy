import { type FormEvent, useState } from "react";
import { useNavigate } from "react-router-dom";
import { createJob } from "@/domains/jobs/lib/api";
import type { CreateJob } from "@/domains/jobs/types";

export function useJobForm() {
  const navigate = useNavigate();
  const [platform, setPlatform] = useState("dy");
  const [operation, setOperation] = useState<CreateJob["operation"]>("detail");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>(null);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    const target = String(fields.get("target")).trim();
    setSaving(true);
    setError(null);
    try {
      const job = await createJob({
        platform,
        operation,
        credential_id: String(fields.get("credential_id")),
        params: {
          ...(operation === "search"
            ? { keywords: target }
            : { urls: target.split(/\s+/) }),
          max_items: Number(fields.get("max_items")),
          comments: fields.get("comments") === "on",
        },
      });
      navigate(`/jobs?created=${encodeURIComponent(job.job_id)}`);
    } catch (failure) {
      setError(failure);
    } finally {
      setSaving(false);
    }
  }
  return {
    platform,
    setPlatform,
    operation,
    setOperation,
    saving,
    error,
    submit,
  };
}

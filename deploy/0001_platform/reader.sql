-- Apply with psql as the schema owner to a dedicated, unprivileged login.
-- Grant only. Omitting bridge does not revoke existing permissions.
GRANT USAGE ON SCHEMA public TO :"reader";
GRANT SELECT ON public.jobs, public.job_results TO :"reader";

\if :{?bridge}
  \if :bridge
    GRANT SELECT (owner_id, device_id, platform, id, intent_id, status, purposes, expires_at, confirmed_at)
      ON public.credentials TO :"reader";
    GRANT SELECT (owner_id, device_id, platform, pending_intent_id, confirm_before)
      ON public.account_authorizations TO :"reader";
  \endif
\endif

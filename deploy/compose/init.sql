-- Synthetic local lab only. These credentials are never production credentials.
CREATE ROLE marai_app LOGIN PASSWORD 'marai_app_lab';
CREATE ROLE marai_agents LOGIN PASSWORD 'marai_agents_lab';
REVOKE ALL ON DATABASE marai FROM PUBLIC;
GRANT CONNECT ON DATABASE marai TO marai_app, marai_agents;
GRANT CREATE ON DATABASE marai TO marai_app;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA agents AUTHORIZATION marai_agents;
ALTER ROLE marai_agents SET search_path = agents;
-- Go migrations run as marai_app; no cross-schema grants to marai_agents.

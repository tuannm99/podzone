SELECT 'CREATE DATABASE design'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'design')\gexec

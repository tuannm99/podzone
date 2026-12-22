SELECT 'CREATE DATABASE mockup'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'mockup')\gexec

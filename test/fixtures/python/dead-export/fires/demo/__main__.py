import uvicorn

# The server loads demo/admin.py by the name it is given and takes `panel` from it, and nothing else.
uvicorn.run("demo.admin:panel", port=8001)

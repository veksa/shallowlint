import docker
import uvicorn

from demo.links import link

# The server loads demo/admin.py by the name it is given and takes `panel` from it, and nothing else.
uvicorn.run("demo.admin:panel", port=8001, root_path=link(docker.__version__))

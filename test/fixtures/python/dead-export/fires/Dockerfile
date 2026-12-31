FROM python:3.13-slim
COPY . /app
# CMD ["uvicorn", "demo.legacy:old_greet"]
CMD ["uvicorn", "demo.server:api", "--host", "0.0.0.0"]

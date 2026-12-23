FROM python:3.12-slim
WORKDIR /app
COPY run.py submission.cpp ./
USER 65534:65534
ENTRYPOINT ["python", "-u", "/app/run.py"]

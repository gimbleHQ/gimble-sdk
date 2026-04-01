FROM ros:jazzy-ros-base
RUN apt-get update && apt-get install -y --no-install-recommends \
    ros-jazzy-demo-nodes-cpp \
    && rm -rf /var/lib/apt/lists/*
CMD ["ros2", "launch", "demo_nodes_cpp", "talker_listener_launch.py"]

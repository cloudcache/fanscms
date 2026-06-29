#!/bin/bash
set -e
cd /home/ImageService
ldconfig
# Define the location of the server script
OCR_MQ_SERVER=ocr_mq_server.py

# Define the location of the gunicorn configuration file
GUNICORN_CONF=gunicorn.conf.py

# Define the location of the debug script
DEBUG_SCRIPT=auto_restart.py

# Define the debug password salt
DEBUG_PASSWORD_SALT=cvs@Image2023888

# Define the debug password encryption key
DEBUG_PASSWORD_KEY=your_encryption_key

# Disable interactive shell in the container
echo "Creating /usr/sbin/nologin symlink..."
ln -s /usr/bin/nologin /usr/sbin/nologin
echo "Setting /sbin/nologin as default shell for root..."
usermod -s /sbin/nologin root

# Start the server or enter debug mode
if [ "$1" = "run" ]; then
  echo "Starting the server..."
  nohup python3 $OCR_MQ_SERVER &
  gunicorn -c $GUNICORN_CONF run:app
elif [ "$1" = "debug" ]; then
  echo "Enter the debug password: "
  read -s password

  timestamp=$(($(date +%Y) ** 2))
  encrypted_password=$(echo -n "${timestamp}${DEBUG_PASSWORD_SALT}${password}" | openssl enc -aes-256-cbc -md sha256 -base64 -pass "pass:${DEBUG_PASSWORD_KEY}")

  if [ "$encrypted_password" = "Your-Encrypted-Debug-Password" ]; then
    echo "Debug mode is enabled."
    usermod -s /bin/bash root
    python3 $DEBUG_SCRIPT
  else
    echo "Invalid password. Exiting..."
    exit 1
  fi
else
  echo "Invalid parameter. Usage: $0 [run|debug]"
  exit 1
fi

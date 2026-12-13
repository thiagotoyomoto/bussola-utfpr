FROM docker.io/library/rabbitmq:4.3.6-management

RUN apt-get update \
 && apt-get install -y --no-install-recommends jq \
 && rm -rf /var/lib/apt/lists/*

COPY rabbitmq.conf /etc/rabbitmq/rabbitmq.conf
COPY extensions.conf /etc/rabbitmq/extensions.conf
COPY definitions.template.json /etc/rabbitmq/definitions.template.json
COPY --chmod=755 entrypoint.sh /usr/local/bin/bussola-entrypoint.sh

ENTRYPOINT ["bussola-entrypoint.sh"]
CMD ["rabbitmq-server"]

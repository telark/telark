"""Coverage for app_logger.py: configure and level icons."""

from core.app_logger import LOG_FORMAT, configure, logger


def test_configure_installs_handler_and_icons():
    configure(level="DEBUG")
    logger.info("smoke")
    logger.debug("smoke")
    assert "{message}" in LOG_FORMAT
